// Package pages is the pages of a room as this app serves them to the devices with a screen: a panel is
// one layout, kept here, made into what a screen draws, with the things in it as they are. A screen names
// what a finger did, and only what its own panel has is done.
package pages

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// Live is a standing line to Home Assistant: how everything is, as it changes, and what to do with it.
// Give it its three addresses and Run it; everything else here asks it.
type Live struct {
	URL   string // ws://supervisor/core/websocket
	REST  string // http://supervisor/core/api
	Token string
	Icons func(ctx context.Context, names []string) (map[string]string, error) // where icons come from, when not from there

	mu    sync.Mutex
	is    view
	on    []func(touched map[string]bool) // nil: anything may be different
	conn  *websocket.Conn
	n     int
	asked map[int]chan answer

	writing sync.Mutex
}

// row is a thing as Home Assistant has it. It is never changed, only another put in its place.
type row struct {
	s string
	a map[string]any
}

func (r *row) name(id string) string {
	if s := text(r.a["friendly_name"]); s != "" {
		return s
	}
	return id
}

// away: it has no state to show. A thing that is only pressed is that too before it was ever pressed.
func (r *row) away() bool { return r == nil || r.s == "" || r.s == "unavailable" || r.s == "unknown" }

type area struct {
	name, floor string
	has         []string // its things, in the order Home Assistant lists them
}

// view is all that is known of the house at one moment. What it points to does not change.
type view struct {
	things map[string]*row
	items  map[string]item   // how a screen moved each thing when it was last there
	areas  map[string]*area  // by their ids
	at     map[string]string // thing -> area
	hidden map[string]bool   // not for a list to pick from
	learnt bool              // the areas are known
	up     bool
	turn   int // one more each time a layout may come out different
	loc    *time.Location
	half   bool // the clock has AM and PM
}

type answer struct {
	is  json.RawMessage
	err error
}

var errAway = errors.New("Home Assistant is not connected.")

func (l *Live) view() view {
	l.mu.Lock()
	defer l.mu.Unlock()
	v := l.is
	v.things, v.items = maps.Clone(v.things), maps.Clone(v.items)
	if v.loc == nil {
		v.loc = time.Local
	}
	return v
}

// glance is what changes most, without a copy of everything.
func (l *Live) glance() (up bool, turn int, loc *time.Location, half, dark bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	sun := l.is.things["sun.sun"]
	loc = l.is.loc
	if loc == nil {
		loc = time.Local
	}
	return l.is.up, l.is.turn, loc, l.is.half, sun != nil && sun.s == "below_horizon"
}

func (l *Live) thing(id string) *row {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.is.things[id]
}

func (l *Live) changed(touched map[string]bool) {
	for _, f := range l.on {
		f(touched)
	}
}

// Run keeps the line up until ctx is done.
func (l *Live) Run(ctx context.Context) {
	wait := time.Second
	for ctx.Err() == nil {
		began := time.Now()
		err := l.once(ctx)
		l.mu.Lock()
		l.conn, l.is.up = nil, false
		for _, c := range l.asked {
			c <- answer{err: errors.New("Home Assistant did not answer.")}
		}
		l.asked = nil
		l.mu.Unlock()
		l.changed(nil)
		if ctx.Err() != nil {
			return
		}
		if time.Since(began) > 30*time.Second {
			wait = time.Second
		}
		slog.Info("The line to Home Assistant closed", "why", err, "again in", wait)
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
		wait = min(wait*2, 30*time.Second)
	}
}

func (l *Live) once(ctx context.Context) error {
	d := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	c, _, err := d.DialContext(ctx, l.URL, nil)
	if err != nil {
		return err
	}
	defer c.Close()
	c.SetReadLimit(64 << 20)
	_ = c.SetReadDeadline(time.Now().Add(15 * time.Second))
	for hello := struct{ Type string }{}; hello.Type != "auth_ok"; {
		if err := c.ReadJSON(&hello); err != nil {
			return err
		}
		switch hello.Type {
		case "auth_required":
			err = c.WriteJSON(map[string]string{"type": "auth", "access_token": l.Token})
		case "auth_invalid":
			err = errors.New("Home Assistant does not let this app in")
		}
		if err != nil {
			return err
		}
	}
	l.mu.Lock()
	l.conn, l.n, l.asked = c, 0, map[int]chan answer{}
	l.mu.Unlock()
	ctx, over := context.WithCancel(ctx)
	defer over()
	again, gone := make(chan bool, 1), make(chan error, 1)
	go func() { gone <- l.read(c, again) }()
	go func() {
		<-ctx.Done()
		c.Close()
	}()
	work := make(chan error, 1)
	go func() {
		work <- func() error {
			if err := l.learn(ctx); err != nil {
				return err
			}
			for _, what := range []string{"area", "floor", "device", "entity"} {
				if _, err := l.ask(ctx, "subscribe_events", map[string]any{"event_type": what + "_registry_updated"}); err != nil {
					return err
				}
			}
			if _, err := l.ask(ctx, "subscribe_entities", nil); err != nil {
				return err
			}
			for {
				select {
				case <-ctx.Done():
					return nil
				case <-again: // registries change in bursts
					select {
					case <-ctx.Done():
						return nil
					case <-time.After(time.Second):
					}
					select {
					case <-again:
					default:
					}
					if err := l.learn(ctx); err != nil {
						return err
					}
				case <-time.After(25 * time.Second):
					if _, err := l.ask(ctx, "ping", nil); err != nil {
						return err
					}
				}
			}
		}()
	}()
	select {
	case err = <-gone:
	case err = <-work:
	}
	return err
}

// event is what subscribe_entities sends: all of them, and then what is different.
type event struct {
	Type string `json:"event_type"`
	A    map[string]struct {
		S string         `json:"s"`
		A map[string]any `json:"a"`
	} `json:"a"`
	C map[string]struct {
		More struct {
			S *string        `json:"s"`
			A map[string]any `json:"a"`
		} `json:"+"`
		Less struct {
			A []string `json:"a"`
		} `json:"-"`
	} `json:"c"`
	R []string `json:"r"`
}

func (l *Live) read(c *websocket.Conn, again chan<- bool) error {
	for {
		_ = c.SetReadDeadline(time.Now().Add(60 * time.Second))
		var said struct {
			ID      int             `json:"id"`
			Type    string          `json:"type"`
			Success bool            `json:"success"`
			Result  json.RawMessage `json:"result"`
			Event   json.RawMessage `json:"event"`
			Error   struct{ Message string }
		}
		if err := c.ReadJSON(&said); err != nil {
			return err
		}
		switch said.Type {
		case "result", "pong":
			a := answer{is: said.Result}
			if said.Type == "result" && !said.Success {
				a.err = fmt.Errorf("Home Assistant refused: %.200s", said.Error.Message)
			}
			l.mu.Lock()
			to := l.asked[said.ID]
			delete(l.asked, said.ID)
			l.mu.Unlock()
			if to != nil {
				to <- a
			}
		case "event":
			var e event
			if err := json.Unmarshal(said.Event, &e); err != nil {
				slog.Warn("Home Assistant said something unknown", "err", err)
			} else if e.Type != "" {
				select {
				case again <- true:
				default:
				}
			} else {
				l.take(e)
			}
		}
	}
}

// told are the attributes a layout is made by.
var told = []string{"friendly_name", "supported_features", "supported_color_modes", "min_color_temp_kelvin", "max_color_temp_kelvin",
	"percentage_step", "min_temp", "max_temp", "target_temp_step", "device_class", "code_format", "entity_id"}

func (l *Live) take(e event) {
	touched := map[string]bool{}
	l.mu.Lock()
	first := !l.is.up
	if first {
		l.is.things = map[string]*row{}
	}
	if l.is.items == nil {
		l.is.items = map[string]item{}
	}
	put := func(id string, now *row) {
		old := l.is.things[id]
		l.is.things[id], touched[id] = now, true
		fresh := old == nil
		if !now.away() { // what it can do is not known of a thing that is away
			if it := now.item(id); it != nil {
				l.is.items[id] = it
			}
			for _, k := range told {
				fresh = fresh || !reflect.DeepEqual(old.a[k], now.a[k])
			}
		}
		if fresh {
			l.is.turn++
		}
	}
	for id, is := range e.A {
		put(id, &row{is.S, is.A})
	}
	for id, c := range e.C {
		now := &row{a: map[string]any{}}
		if old := l.is.things[id]; old != nil {
			now.s, now.a = old.s, maps.Clone(old.a)
			if now.a == nil {
				now.a = map[string]any{}
			}
		}
		if c.More.S != nil {
			now.s = *c.More.S
		}
		maps.Copy(now.a, c.More.A)
		for _, k := range c.Less.A {
			delete(now.a, k)
		}
		put(id, now)
	}
	for _, id := range e.R {
		delete(l.is.things, id)
		touched[id] = true
		l.is.turn++
	}
	l.is.up = true
	l.mu.Unlock()
	if first {
		touched = nil
	}
	l.changed(touched)
}

// learn asks for the areas and what is in them.
func (l *Live) learn(ctx context.Context) error {
	var areas []struct {
		ID    string `json:"area_id"`
		Name  string `json:"name"`
		Floor string `json:"floor_id"`
	}
	var floors []struct {
		ID   string `json:"floor_id"`
		Name string `json:"name"`
	}
	var devices []struct {
		ID   string `json:"id"`
		Area string `json:"area_id"`
	}
	var things struct {
		Entities []struct {
			ID       string `json:"ei"`
			Area     string `json:"ai"`
			Device   string `json:"di"`
			Hidden   bool   `json:"hb"`
			Category *int   `json:"ec"`
		} `json:"entities"`
		Categories map[string]string `json:"entity_categories"`
	}
	var config struct {
		Country *string `json:"country"`
		Zone    string  `json:"time_zone"`
	}
	for _, q := range []struct {
		what string
		to   any
		need bool
	}{{"config/area_registry/list", &areas, true}, {"config/floor_registry/list", &floors, false}, {"config/device_registry/list", &devices, true},
		{"config/entity_registry/list_for_display", &things, true}, {"get_config", &config, false}} {
		b, err := l.ask(ctx, q.what, nil)
		if err == nil {
			err = json.Unmarshal(b, q.to)
		}
		if err != nil && q.need {
			return fmt.Errorf("%s: %w", q.what, err)
		}
	}
	floor, of := map[string]string{}, map[string]string{}
	for _, f := range floors {
		floor[f.ID] = f.Name
	}
	in, at, hidden := map[string]*area{}, map[string]string{}, map[string]bool{}
	for _, a := range areas {
		in[a.ID] = &area{name: a.Name, floor: floor[a.Floor]}
	}
	for _, d := range devices {
		of[d.ID] = d.Area
	}
	for _, t := range things.Entities {
		a := t.Area
		if a == "" {
			a = of[t.Device]
		}
		hidden[t.ID] = t.Hidden || t.Category != nil && things.Categories[fmt.Sprint(*t.Category)] == "config"
		if in[a] == nil {
			continue
		}
		if at[t.ID] = a; !t.Hidden && t.Category == nil {
			in[a].has = append(in[a].has, t.ID)
		}
	}
	loc, err := time.LoadLocation(config.Zone)
	if err != nil || config.Zone == "" {
		loc = time.Local
	}
	l.mu.Lock()
	l.is.areas, l.is.at, l.is.hidden, l.is.loc, l.is.learnt = in, at, hidden, loc, true
	l.is.half = config.Country == nil || slices.Contains([]string{"US", "CA", "AU", "NZ", "PH", "IN", "MX"}, *config.Country)
	l.is.turn++
	l.mu.Unlock()
	l.changed(nil)
	return nil
}

func (l *Live) ask(ctx context.Context, what string, more map[string]any) (json.RawMessage, error) {
	ctx, done := context.WithTimeout(ctx, 15*time.Second)
	defer done()
	to := make(chan answer, 1)
	l.writing.Lock() // the numbers have to arrive in their order
	l.mu.Lock()
	c := l.conn
	if c == nil {
		l.mu.Unlock()
		l.writing.Unlock()
		return nil, errAway
	}
	l.n++
	n := l.n
	l.asked[n] = to
	l.mu.Unlock()
	q := map[string]any{"id": n, "type": what}
	maps.Copy(q, more)
	_ = c.SetWriteDeadline(time.Now().Add(10 * time.Second))
	err := c.WriteJSON(q)
	l.writing.Unlock()
	if err != nil {
		return nil, errAway
	}
	select {
	case a := <-to:
		return a.is, a.err
	case <-ctx.Done():
		l.mu.Lock()
		delete(l.asked, n)
		l.mu.Unlock()
		return nil, errors.New("Home Assistant did not answer.")
	}
}

// call has Home Assistant do something with things.
func (l *Live) call(ctx context.Context, action string, data map[string]any, things ...string) error {
	domain, service, _ := strings.Cut(action, ".")
	if data == nil {
		data = map[string]any{}
	}
	_, err := l.ask(ctx, "call_service", map[string]any{"domain": domain, "service": service, "service_data": data,
		"target": map[string]any{"entity_id": things}})
	return err
}

// said is what a service answers of each thing.
func (l *Live) said(ctx context.Context, action string, data map[string]any, to any, things ...string) error {
	domain, service, _ := strings.Cut(action, ".")
	b, err := l.ask(ctx, "call_service", map[string]any{"domain": domain, "service": service, "service_data": data,
		"target": map[string]any{"entity_id": things}, "return_response": true})
	if err != nil {
		return err
	}
	var is struct {
		Response json.RawMessage `json:"response"`
	}
	if err := json.Unmarshal(b, &is); err != nil {
		return err
	}
	return json.Unmarshal(is.Response, to)
}

func (l *Live) get(ctx context.Context, path string, most int64) ([]byte, error) {
	q, err := http.NewRequestWithContext(ctx, http.MethodGet, l.REST+path, nil)
	if err != nil {
		return nil, err
	}
	q.Header.Set("Authorization", "Bearer "+l.Token)
	return fetch(http.DefaultClient, q, most)
}

func fetch(c *http.Client, q *http.Request, most int64) ([]byte, error) {
	resp, err := c.Do(q)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > most {
		return nil, errors.New(resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, most+1))
	if err == nil && int64(len(b)) > most {
		err = errors.New("it is too large")
	}
	return b, err
}

// ------------------------------------------------------------------- icons

// open asks for what Home Assistant gives anybody, its icons, at its own address: the way an app has to
// it ends at its API. Nothing secret goes there, so whose certificate it shows is no matter.
var open = &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}

func (l *Live) site(ctx context.Context) string {
	u, err := url.Parse(l.REST)
	if err != nil || u.Hostname() != "supervisor" {
		return strings.TrimSuffix(l.REST, "/api")
	}
	var core struct {
		Data struct {
			Port int  `json:"port"`
			SSL  bool `json:"ssl"`
		} `json:"data"`
	}
	core.Data.Port = 8123
	if q, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://supervisor/core/info", nil); err == nil {
		q.Header.Set("Authorization", "Bearer "+l.Token)
		if b, err := fetch(http.DefaultClient, q, 1<<20); err == nil {
			_ = json.Unmarshal(b, &core)
		}
	}
	return fmt.Sprintf("%s://homeassistant:%d", map[bool]string{true: "https", false: "http"}[core.Data.SSL], core.Data.Port)
}

// icons finds the paths of Material Design icons, which Home Assistant has in some fifty files. One it
// does not have is there with no path.
func (l *Live) icons(ctx context.Context, names []string) (map[string]string, error) {
	if l.Icons != nil {
		return l.Icons(ctx, names)
	}
	base := l.site(ctx) + "/static/mdi/"
	get := func(name string, to any) error {
		q, err := http.NewRequestWithContext(ctx, http.MethodGet, base+name, nil)
		if err != nil {
			return err
		}
		b, err := fetch(open, q, 8<<20)
		if err != nil {
			return err
		}
		return json.Unmarshal(b, to)
	}
	var list struct {
		Parts []struct {
			Start string `json:"start"`
			File  string `json:"file"`
		} `json:"parts"`
	}
	if err := get("iconMetadata.json", &list); err != nil {
		return nil, errors.New("Home Assistant did not send its icons.")
	}
	in := map[string][]string{}
	for _, name := range names {
		plain, file := strings.TrimPrefix(name, "mdi:"), ""
		for _, p := range list.Parts {
			if p.Start != "" && plain < p.Start {
				break
			}
			file = p.File
		}
		in[file] = append(in[file], plain)
	}
	out := map[string]string{}
	for file, some := range in {
		var paths map[string]string
		if err := get(url.PathEscape(file)+".json", &paths); err != nil {
			return out, errors.New("Home Assistant did not send its icons.")
		}
		for _, plain := range some {
			out["mdi:"+plain] = paths[plain]
		}
	}
	return out, nil
}

// rounded is v with so many places, as its decimals are, halves to the even one.
func rounded(v float64, places int) float64 {
	out, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'f', places, 64), 64)
	return out
}
