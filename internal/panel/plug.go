package panel

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// A device that is a guest of another system cannot say when it is charged. A smart plug can hold its battery
// between two levels instead, by an automation of Home Assistant's that is made here and that the owner sees
// and changes there like any other.

// Plug is a switch that could be the one the charger is in.
type Plug struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	near int    // the lower, the likelier
}

// Held is how a device's battery is looked after.
type Held struct {
	Battery string `json:"battery"` // its sensor; "" when Home Assistant has none
	Plugs   []Plug `json:"plugs"`
	Plug    string `json:"plug"` // the one in use, or ""
	Low     int    `json:"low"`
	High    int    `json:"high"`
	Words   string `json:"words"` // the automation as text, for who would rather paste it
}

const lowest, highest = 40, 80 // what is offered at first; a battery lives longest in between

// hold is the automation. It looks at how things are, not only at changes, so that one missed while Home
// Assistant was down is made good; and when the device says nothing, the plug is on.
func hold(name, battery, plug string, low, high int) map[string]any {
	is := func(state string) map[string]any {
		return map[string]any{"condition": "state", "entity_id": battery, "state": state, "for": map[string]any{"minutes": 10}}
	}
	turn := func(to string) []any {
		return []any{map[string]any{"action": "switch.turn_" + to, "target": map[string]any{"entity_id": plug}}}
	}
	return map[string]any{
		"alias":       "Battery of " + name,
		"description": "Holds the battery between two levels with the plug its charger is in. Made by OpenIgor.",
		"mode":        "single",
		"triggers": []any{
			map[string]any{"trigger": "state", "entity_id": battery},
			map[string]any{"trigger": "time_pattern", "minutes": "/10"},
		},
		"conditions": []any{},
		"actions": []any{map[string]any{"choose": []any{
			map[string]any{"conditions": []any{map[string]any{"condition": "or", "conditions": []any{
				map[string]any{"condition": "numeric_state", "entity_id": battery, "below": low}, is("unavailable"), is("unknown")}}}, "sequence": turn("on")},
			map[string]any{"conditions": []any{map[string]any{"condition": "numeric_state", "entity_id": battery, "above": high}}, "sequence": turn("off")},
		}}},
	}
}

func holdID(device string) string { return "openigor_battery_" + device }

// Held says how it is, and what there is to choose from.
func (h House) Held(ctx context.Context, device string) (o Held, err error) {
	ctx, done := context.WithTimeout(ctx, 15*time.Second)
	defer done()
	t, err := h.call(ctx)
	if err != nil {
		return o, err
	}
	defer t.c.Close()
	var devices []registered
	var entities []struct {
		EntityID string  `json:"entity_id"`
		UniqueID string  `json:"unique_id"`
		Device   string  `json:"device_id"`
		Area     string  `json:"area_id"`
		Hidden   *string `json:"hidden_by"`
		Sort     *string `json:"entity_category"`
	}
	var states []struct {
		EntityID   string `json:"entity_id"`
		Attributes struct {
			Name  string `json:"friendly_name"`
			Class string `json:"device_class"`
		} `json:"attributes"`
	}
	for _, q := range []struct {
		what string
		to   any
	}{{"config/device_registry/list", &devices}, {"config/entity_registry/list", &entities}, {"get_states", &states}} {
		if err := t.ask(q.what, nil, false, q.to); err != nil {
			return o, err
		}
	}
	of := map[string]registered{}
	for _, d := range devices {
		of[d.ID] = d
	}
	me := of[device]
	area, not := map[string]string{}, map[string]bool{}
	for _, e := range entities {
		area[e.EntityID] = cmp.Or(e.Area, of[e.Device].Area)
		not[e.EntityID] = e.Hidden != nil || e.Sort != nil || of[e.Device].Manufacturer == "OpenIgor"
		if e.Device == device && strings.HasPrefix(e.EntityID, "sensor.") && (strings.HasSuffix(e.UniqueID, "-battery") || strings.HasSuffix(e.EntityID, "_battery")) {
			o.Battery = e.EntityID
		}
	}
	o.Plugs = []Plug{}
	for _, s := range states {
		if !strings.HasPrefix(s.EntityID, "switch.") || not[s.EntityID] {
			continue
		}
		p := Plug{ID: s.EntityID, Name: cmp.Or(s.Attributes.Name, s.EntityID)}
		if me.Area == "" || area[s.EntityID] != me.Area {
			p.near = 1
		}
		if s.Attributes.Class != "outlet" {
			p.near += 2
		}
		o.Plugs = append(o.Plugs, p)
	}
	slices.SortFunc(o.Plugs, func(a, b Plug) int {
		return cmp.Or(a.near-b.near, strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)))
	})
	o.Low, o.High = lowest, highest
	if b, code, err := h.rest(ctx, http.MethodGet, "/config/automation/config/"+holdID(device), nil); err != nil {
		return o, err
	} else if code == http.StatusOK {
		o.read(b)
	}
	b, err := yaml.Marshal(hold(cmp.Or(me.NameByUser, me.Name), cmp.Or(o.Battery, "sensor.the_battery"), cmp.Or(o.Plug, "switch.the_plug"), o.Low, o.High))
	o.Words = string(b)
	return o, err
}

// read finds the plug and the levels in the automation, as far as the owner left it the way it was made.
func (o *Held) read(b []byte) {
	var a struct {
		Actions []struct {
			Choose []struct {
				Conditions []struct {
					Above      any `json:"above"`
					Conditions []struct {
						Below any `json:"below"`
					} `json:"conditions"`
				} `json:"conditions"`
				Sequence []struct {
					Target struct {
						ID string `json:"entity_id"`
					} `json:"target"`
				} `json:"sequence"`
			} `json:"choose"`
		} `json:"actions"`
	}
	if json.Unmarshal(b, &a) != nil || len(a.Actions) == 0 {
		return
	}
	for _, c := range a.Actions[0].Choose {
		for _, s := range c.Sequence {
			o.Plug = s.Target.ID
		}
		for _, w := range c.Conditions {
			if n, ok := w.Above.(float64); ok {
				o.High = int(n)
			}
			for _, w := range w.Conditions {
				if n, ok := w.Below.(float64); ok {
					o.Low = int(n)
				}
			}
		}
	}
}

// Hold makes the automation, changes it, or with no plug takes it away.
func (h House) Hold(ctx context.Context, device, plug string, low, high int) error {
	if low < 10 || high > 95 || high-low < 10 {
		return errors.New("the levels are too close, or too near the ends")
	}
	ctx, done := context.WithTimeout(ctx, 30*time.Second)
	defer done()
	at := "/config/automation/config/" + holdID(device)
	if plug == "" {
		b, code, err := h.rest(ctx, http.MethodDelete, at, nil)
		if err == nil && code != http.StatusOK && code != http.StatusNotFound {
			err = fmt.Errorf("Home Assistant said %d: %.200s", code, b)
		}
		return err
	}
	o, err := h.Held(ctx, device)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(o.Plugs, func(p Plug) bool { return p.ID == plug })
	if i < 0 {
		return errors.New("Home Assistant has no such plug")
	}
	if o.Battery == "" {
		return errors.New("Home Assistant has no battery sensor for this device")
	}
	name := strings.TrimSuffix(o.Battery, "_battery")
	if all, err := h.Find(ctx); err == nil {
		if i := slices.IndexFunc(all, func(f Found) bool { return f.ID == device }); i >= 0 {
			name = all[i].Name
		}
	}
	b, code, err := h.rest(ctx, http.MethodPost, at, hold(name, o.Battery, plug, low, high))
	if err == nil && code != http.StatusOK {
		err = fmt.Errorf("Home Assistant said %d: %.200s", code, b)
	}
	return err
}

func (h House) rest(ctx context.Context, method, path string, body any) ([]byte, int, error) {
	var in io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		in = bytes.NewReader(b)
	}
	q, err := http.NewRequestWithContext(ctx, method, h.REST+path, in)
	if err != nil {
		return nil, 0, err
	}
	q.Header.Set("Authorization", "Bearer "+h.Token)
	q.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(q)
	if err != nil {
		return nil, 0, errors.New("Home Assistant did not answer")
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return b, resp.StatusCode, err
}

func (p *Panel) plugging(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/plug/{id}", func(w http.ResponseWriter, r *http.Request) {
		if f, ok := p.device(r.PathValue("id")); !ok || p.Held == nil {
			http.NotFound(w, r)
		} else if o, err := p.Held(r.Context(), f.ID); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
		} else {
			answer(w, o)
		}
	})
	mux.HandleFunc("POST /api/plug/{id}", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Plug      string
			Low, High int
		}
		if f, ok := p.device(r.PathValue("id")); !ok || p.Hold == nil {
			http.NotFound(w, r)
		} else if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1000)).Decode(&q) != nil {
			http.Error(w, "That could not be read.", http.StatusBadRequest)
		} else if err := p.Hold(r.Context(), f.ID, q.Plug, q.Low, q.High); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
		}
	})
}
