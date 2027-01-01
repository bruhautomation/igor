package panel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// Found is a device as Home Assistant knows it.
type Found struct {
	ID      string // the same for as long as the device is in Home Assistant
	Name    string
	Room    string
	Address string          // its IP address
	Code    string          // what lets one in
	Area    string          // the room as Home Assistant names it to itself
	Picks   map[string]Pick // what Home Assistant keeps for it: the assistants that answer
	MAC     string          // bare
	Entry   string          // what Home Assistant calls the connection to it
}

// House asks Home Assistant for the devices there are, over the line an app is given.
type House struct {
	URL   string // ws://supervisor/core/websocket
	REST  string // http://supervisor/core/api
	Core  string // http://homeassistant:8123, for photos
	Token string
	Near  *Knocks // the devices that said themselves where they are
}

type registered struct {
	ID           string   `json:"id"`
	Manufacturer string   `json:"manufacturer"`
	Name         string   `json:"name"`
	NameByUser   string   `json:"name_by_user"`
	Area         string   `json:"area_id"`
	Disabled     *string  `json:"disabled_by"`
	Kind         *string  `json:"entry_type"` // "service" is this app itself, as Home Assistant lists it
	Entry        string   `json:"primary_config_entry"`
	Entries      []string `json:"config_entries"`

	Connections [][]string `json:"connections"`
}

// talk is a line to Home Assistant for as long as a question takes.
type talk struct {
	c *websocket.Conn
	n int
}

func (h House) call(ctx context.Context) (*talk, error) {
	c, resp, err := websocket.DefaultDialer.DialContext(ctx, h.URL, nil)
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusUnauthorized {
			return nil, errors.New("Home Assistant does not let this app in")
		}
		return nil, fmt.Errorf("Home Assistant did not answer: %w", err)
	}
	c.SetReadLimit(64 << 20)
	until, _ := ctx.Deadline()
	_ = c.SetReadDeadline(until)
	_ = c.SetWriteDeadline(until)
	var hello struct{ Type string }
	for hello.Type != "auth_ok" {
		if err = c.ReadJSON(&hello); err != nil {
			break
		}
		if hello.Type == "auth_required" {
			err = c.WriteJSON(map[string]string{"type": "auth", "access_token": h.Token})
		} else if hello.Type == "auth_invalid" {
			err = errors.New("Home Assistant does not let this app in")
		}
		if err != nil {
			break
		}
	}
	if err != nil {
		c.Close()
		return nil, err
	}
	return &talk{c: c}, nil
}

// ask puts one question. With an event, it waits for the first of those and not for the answer.
func (t *talk) ask(what string, more map[string]any, event bool, to any) error {
	t.n++
	q := map[string]any{"id": t.n, "type": what}
	maps.Copy(q, more)
	if err := t.c.WriteJSON(q); err != nil {
		return err
	}
	for {
		var a struct {
			ID      int             `json:"id"`
			Type    string          `json:"type"`
			Success bool            `json:"success"`
			Result  json.RawMessage `json:"result"`
			Event   json.RawMessage `json:"event"`
			Error   struct{ Message string }
		}
		if err := t.c.ReadJSON(&a); err != nil {
			return err
		}
		switch {
		case a.ID != t.n:
		case a.Type == "event" && event:
			return json.Unmarshal(a.Event, to)
		case a.Type == "result" && !a.Success:
			return fmt.Errorf("%s: %s", what, a.Error.Message)
		case a.Type == "result" && !event:
			if to == nil {
				return nil
			}
			return json.Unmarshal(a.Result, to)
		}
	}
}

// Find lists them.
func (h House) Find(ctx context.Context) ([]Found, error) {
	ctx, done := context.WithTimeout(ctx, 15*time.Second)
	defer done()
	t, err := h.call(ctx)
	if err != nil {
		return nil, err
	}
	defer t.c.Close()
	var devices []registered
	var entities []struct {
		EntityID string `json:"entity_id"`
		UniqueID string `json:"unique_id"`
		Device   string `json:"device_id"`
		Platform string `json:"platform"`
	}
	var areas []struct {
		ID   string `json:"area_id"`
		Name string `json:"name"`
	}
	var states []struct {
		EntityID   string `json:"entity_id"`
		State      string `json:"state"`
		Attributes struct {
			Options []string `json:"options"`
		} `json:"attributes"`
	}
	for _, q := range []struct {
		what string
		to   any
	}{{"config/device_registry/list", &devices}, {"config/entity_registry/list", &entities}, {"config/area_registry/list", &areas}, {"get_states", &states}} {
		if err := t.ask(q.what, nil, false, q.to); err != nil {
			return nil, err
		}
	}
	room, state, options := map[string]string{}, map[string]string{}, map[string][]string{}
	for _, a := range areas {
		room[a.ID] = a.Name
	}
	for _, s := range states {
		state[s.EntityID], options[s.EntityID] = s.State, s.Attributes.Options
	}
	// Other integrations list a device once more and copy its maker, as Music Assistant does with its players.
	direct := map[string]bool{}
	for _, e := range entities {
		if e.Platform == "esphome" {
			direct[e.Device] = true
		}
	}
	out := []Found{}
	for _, d := range devices {
		if !ours(d.Manufacturer) || d.Disabled != nil || d.Kind != nil || !direct[d.ID] {
			continue
		}
		f := Found{ID: d.ID, Name: d.Name, Room: room[d.Area], Area: d.Area, Entry: d.Entry}
		for _, c := range d.Connections {
			if len(c) == 2 && c[0] == "mac" {
				f.MAC = bare(c[1])
			}
		}
		if d.NameByUser != "" {
			f.Name = d.NameByUser
		}
		for _, e := range entities {
			v := state[e.EntityID]
			if e.Device != d.ID || v == "" || v == "unavailable" || v == "unknown" {
				continue
			}
			is := func(name string) bool {
				return strings.HasSuffix(e.UniqueID, name) || strings.HasSuffix(e.EntityID, "_"+name)
			}
			if is("settings_code") {
				f.Code = v
			} else if is("ip_address") {
				f.Address = v
			} else if k := pickOf(e.UniqueID); k != "" && strings.HasPrefix(e.EntityID, "select.") {
				if f.Picks == nil {
					f.Picks = map[string]Pick{}
				}
				f.Picks[k] = Pick{e.EntityID, v, options[e.EntityID]}
			}
		}
		out = append(out, f)
	}
	slices.SortFunc(out, func(a, b Found) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out, nil
}

// New is a device on the network that is not in Home Assistant yet.
type New struct {
	ID      string `json:"id"` // its MAC address, bare
	Name    string `json:"name"`
	Address string `json:"address"`
	Model   string `json:"model"`
	flow    string // Home Assistant has found it as well, and only waits for a yes
}

// Room is an area.
type Room struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func bare(mac string) string {
	return strings.ToLower(strings.NewReplacer(":", "", "-", "").Replace(mac))
}

// New lists the devices that could be added, and the rooms to put them in.
func (h House) New(ctx context.Context) ([]New, []Room, error) {
	ctx, done := context.WithTimeout(ctx, 15*time.Second)
	defer done()
	t, err := h.call(ctx)
	if err != nil {
		return nil, nil, err
	}
	defer t.c.Close()
	var areas []struct {
		ID   string `json:"area_id"`
		Name string `json:"name"`
	}
	var devices []registered
	var flows []struct {
		ID      string `json:"flow_id"`
		Handler string `json:"handler"`
		Context struct {
			UniqueID string `json:"unique_id"`
		} `json:"context"`
		Step string `json:"step_id"`
	}
	if err := t.ask("config/area_registry/list", nil, false, &areas); err != nil {
		return nil, nil, err
	}
	if err := t.ask("config/device_registry/list", nil, false, &devices); err != nil {
		return nil, nil, err
	}
	if err := t.ask("config_entries/flow/progress", nil, false, &flows); err != nil {
		return nil, nil, err
	}
	var near struct {
		Add []struct {
			Name       string         `json:"name"`
			Type       string         `json:"type"`
			Properties map[string]any `json:"properties"`
			Addresses  []string       `json:"ip_addresses"`
		} `json:"add"`
	}
	if err := t.ask("zeroconf/subscribe_discovery", nil, true, &near); err != nil {
		return nil, nil, err
	}
	rooms, out, here := []Room{}, []New{}, map[string]bool{}
	for _, a := range areas {
		rooms = append(rooms, Room{a.ID, a.Name})
	}
	slices.SortFunc(rooms, func(a, b Room) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	// What looks after the network lists every device on it, a new one too.
	known, err := t.esphome()
	for _, d := range devices {
		if err == nil && len(d.Entries) > 0 && !slices.ContainsFunc(d.Entries, func(e string) bool { return known[e] }) {
			continue
		}
		for _, c := range d.Connections {
			if len(c) == 2 && c[0] == "mac" {
				here[bare(c[1])] = true
			}
		}
	}
	for _, d := range near.Add {
		say := func(k string) string { s, _ := d.Properties[k].(string); return s }
		n := New{ID: bare(say("mac")), Name: say("friendly_name"), Model: say("board")}
		// Firmware for a microcontroller names its processor as the platform, and Igor as the project.
		maker, project, _ := strings.Cut(say("project_name"), ".")
		firmware := ours(maker)
		if firmware {
			n.Model = strings.ReplaceAll(project, "-", " ")
		}
		if !strings.HasPrefix(d.Type, "_esphomelib.") || !ours(say("platform")) && !firmware || n.ID == "" || here[n.ID] {
			continue
		}
		if n.Name == "" {
			n.Name, _, _ = strings.Cut(d.Name, ".")
		}
		for _, a := range d.Addresses {
			if strings.Count(a, ".") == 3 {
				n.Address = a
			}
		}
		for _, f := range flows {
			if f.Handler == "esphome" && bare(f.Context.UniqueID) == n.ID && f.Step != keyStep {
				n.flow = f.ID
			}
		}
		if n.Address != "" {
			here[n.ID] = true
			out = append(out, n)
		}
	}
	for _, n := range h.Near.near() {
		if !here[n.ID] {
			out = append(out, n)
		}
	}
	return out, rooms, nil
}

// Rename gives a device another name and room. A room that is not there yet is made: "+" and its name.
// It answers what the room is called.
func (h House) Rename(ctx context.Context, id, name, room string) (string, error) {
	ctx, done := context.WithTimeout(ctx, 15*time.Second)
	defer done()
	t, err := h.call(ctx)
	if err != nil {
		return "", err
	}
	defer t.c.Close()
	type area struct {
		ID   string `json:"area_id"`
		Name string `json:"name"`
	}
	var areas []area
	if err := t.ask("config/area_registry/list", nil, false, &areas); err != nil {
		return "", err
	}
	is := area{}
	if n, made := strings.CutPrefix(room, "+"); made {
		n = strings.TrimSpace(n)
		if i := slices.IndexFunc(areas, func(a area) bool { return strings.EqualFold(a.Name, n) }); i >= 0 {
			is = areas[i]
		} else if err := t.ask("config/area_registry/create", map[string]any{"name": n}, false, &is); err != nil {
			return "", err
		}
	} else if room != "" {
		i := slices.IndexFunc(areas, func(a area) bool { return a.ID == room })
		if i < 0 {
			return "", errors.New("Home Assistant has no such room")
		}
		is = areas[i]
	}
	q := map[string]any{"device_id": id, "name_by_user": name, "area_id": nil}
	if is.ID != "" {
		q["area_id"] = is.ID
	}
	return is.Name, t.ask("config/device_registry/update", q, false, nil)
}

// Sun is when it rises and sets next, and the time zone.
func (h House) Sun(ctx context.Context) (rise, set time.Time, zone string, err error) {
	ctx, done := context.WithTimeout(ctx, 15*time.Second)
	defer done()
	t, err := h.call(ctx)
	if err != nil {
		return rise, set, zone, err
	}
	defer t.c.Close()
	var config struct {
		Zone string `json:"time_zone"`
	}
	if err = t.ask("get_config", nil, false, &config); err != nil {
		return rise, set, zone, err
	}
	zone = config.Zone
	var states []struct {
		EntityID   string `json:"entity_id"`
		Attributes struct {
			Rise time.Time `json:"next_rising"`
			Set  time.Time `json:"next_setting"`
		} `json:"attributes"`
	}
	if err = t.ask("get_states", nil, false, &states); err != nil {
		// Something else may have a next_rising of another kind.
		return rise, set, zone, err
	}
	for _, s := range states {
		if s.EntityID == "sun.sun" {
			return s.Attributes.Rise, s.Attributes.Set, zone, nil
		}
	}
	return rise, set, zone, errors.New("there is no sun")
}

// Photos are some of a folder of Home Assistant's media, read, for the previews.
func (h House) Photos(ctx context.Context, folder string, most int) (out [][]byte, err error) {
	ctx, done := context.WithTimeout(ctx, 25*time.Second)
	defer done()
	t, err := h.call(ctx)
	if err != nil {
		return nil, err
	}
	defer t.c.Close()
	root := strings.Trim(folder, "/ ")
	if !strings.HasPrefix(root, "media-source:") {
		root = strings.TrimRight("media-source://media_source/local/"+root, "/")
	}
	var ids []string
	for todo, n := []string{root}, 0; len(todo) > 0 && n < 12 && len(ids) < most*8; n++ {
		var m struct {
			Children []struct {
				Title  string `json:"title"`
				ID     string `json:"media_content_id"`
				Kind   string `json:"media_content_type"`
				Folder bool   `json:"can_expand"`
			} `json:"children"`
		}
		if err := t.ask("media_source/browse_media", map[string]any{"media_content_id": todo[0]}, false, &m); err != nil && n == 0 {
			return nil, err
		}
		todo = todo[1:]
		for _, k := range m.Children {
			if k.Folder {
				todo = append(todo, k.ID)
			} else if k.Kind == "image/jpeg" || k.Kind == "image/png" {
				ids = append(ids, k.ID)
			}
		}
	}
	for i := range min(most, len(ids)) {
		var r struct {
			URL string `json:"url"`
		}
		if t.ask("media_source/resolve_media", map[string]any{"media_content_id": ids[i*len(ids)/most%len(ids)]}, false, &r) != nil || !strings.HasPrefix(r.URL, "/") {
			continue
		}
		q, err := http.NewRequestWithContext(ctx, http.MethodGet, h.Core+r.URL, nil) // the address is signed
		if err != nil {
			continue
		}
		resp, err := http.DefaultClient.Do(q)
		if err != nil {
			return out, err
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, 30<<20))
		resp.Body.Close()
		if err == nil && resp.StatusCode == http.StatusOK {
			out = append(out, b)
		}
	}
	return out, nil
}

// step is what Home Assistant answers while something is added.
type step struct {
	Type   string            `json:"type"`
	Flow   string            `json:"flow_id"`
	Step   string            `json:"step_id"`
	Reason string            `json:"reason"`
	Errors map[string]string `json:"errors"`
	Result struct {
		Entry string `json:"entry_id"`
	} `json:"result"`
}

func (h House) post(ctx context.Context, path string, body any) (s step, err error) {
	b, _ := json.Marshal(body)
	q, err := http.NewRequestWithContext(ctx, http.MethodPost, h.REST+path, bytes.NewReader(b))
	if err != nil {
		return s, err
	}
	q.Header.Set("Authorization", "Bearer "+h.Token)
	q.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(q)
	if err != nil {
		return s, errors.New("Home Assistant did not answer")
	}
	defer resp.Body.Close()
	b, _ = io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return s, fmt.Errorf("Home Assistant said %s: %.200s", resp.Status, b)
	}
	return s, json.Unmarshal(b, &s)
}

// keyStep is where Home Assistant asks somebody to type a device's key.
const keyStep = "encryption_key"

// ErrLocked is a device that keeps to a Home Assistant which no longer knows its key.
var ErrLocked = errors.New("it still belongs to a Home Assistant that does not know its key any more")

// Key is what the line between Home Assistant and a device is locked with. Nobody needs it as long as
// the app adds the devices; it is there for whoever wants to keep it.
func (h House) Key(ctx context.Context, entry string) (string, error) {
	ctx, done := context.WithTimeout(ctx, 15*time.Second)
	defer done()
	t, err := h.call(ctx)
	if err != nil {
		return "", err
	}
	defer t.c.Close()
	var r struct {
		Key string `json:"encryption_key"`
	}
	if err := t.ask("esphome/get_encryption_key", map[string]any{"entry_id": entry}, false, &r); err != nil {
		return "", err
	}
	if r.Key == "" {
		return "", errors.New("Home Assistant has no key for it")
	}
	return r.Key, nil
}

// Add puts a device into Home Assistant, which gives it a key of its own as it does, and into a room.
// One that has just forgotten its key is added afresh: what Home Assistant noted of it before counts no more.
func (h House) Add(ctx context.Context, id, room string, afresh bool) error {
	ctx, done := context.WithTimeout(ctx, 60*time.Second)
	defer done()
	all, _, err := h.New(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(all, func(n New) bool { return n.ID == id })
	if i < 0 {
		return errors.New("it is not on the network any more, or it was added already")
	}
	s := step{Flow: all[i].flow}
	if s.Flow != "" && !afresh {
		s, err = h.post(ctx, "/config/config_entries/flow/"+s.Flow, map[string]any{})
	} else if s, err = h.post(ctx, "/config/config_entries/flow", map[string]any{"handler": "esphome"}); err == nil && s.Type == "form" {
		s, err = h.post(ctx, "/config/config_entries/flow/"+s.Flow, map[string]any{"host": all[i].Address, "port": 6053})
	}
	for tries := 0; err == nil && s.Type == "form" && len(s.Errors) == 0 && s.Step != keyStep && tries < 3; tries++ { // it asks once more whether to
		s, err = h.post(ctx, "/config/config_entries/flow/"+s.Flow, map[string]any{})
	}
	if err != nil {
		return err
	}
	if s.Step == keyStep {
		return ErrLocked
	}
	if s.Type != "create_entry" {
		why := s.Reason
		for _, e := range s.Errors {
			why = e
		}
		return fmt.Errorf("Home Assistant did not add it (%s). Finish it under Settings, Devices", strings.TrimSpace(why+" "+s.Step))
	}
	if room == "" {
		return nil
	}
	// The device is there a moment after its entry is.
	t, err := h.call(ctx)
	if err != nil {
		return err
	}
	defer t.c.Close()
	for range 20 {
		var devices []struct {
			ID          string     `json:"id"`
			Connections [][]string `json:"connections"`
		}
		if err := t.ask("config/device_registry/list", nil, false, &devices); err != nil {
			return err
		}
		for _, d := range devices {
			for _, c := range d.Connections {
				if len(c) == 2 && c[0] == "mac" && bare(c[1]) == id {
					return t.ask("config/device_registry/update", map[string]any{"device_id": d.ID, "area_id": room}, false, nil)
				}
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return errors.New("it was added, but not put into its room")
}

// ours is whether a device says it runs Igor. One with a version before 0.9.9 says it in the old way.
func ours(maker string) bool { return maker == "Igor" || maker == "OpenIgor" } // the second up to 0.9.8, or they could not be updated
