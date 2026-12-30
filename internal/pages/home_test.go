package pages

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

const token = "a token of the test's own"

// home is a pretend Home Assistant: its websocket, its pictures and its icons.
type home struct {
	*house
	srv *httptest.Server

	mu     sync.Mutex
	lines  map[*websocket.Conn]*homeLine
	calls  []string // "scene.turn_on {...} [scene.x]"
	refuse string   // an action it does not do
	asked  map[string]int
}

type homeLine struct {
	mu  sync.Mutex
	c   *websocket.Conn
	sub int
}

func (l *homeLine) write(v any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	_ = l.c.WriteJSON(v)
}

func newHome(t testing.TB) *home {
	h := &home{house: readHouse(t, "testdata"), lines: map[*websocket.Conn]*homeLine{}, asked: map[string]int{}}
	h.Icons["mdi:lightbulb-group"], h.Icons["mdi:thermostat"] = "M2 2H22V22Z", "M2 2H22V22Z"
	if real, err := os.ReadFile(os.Getenv("PAGES_ICONS")); err == nil { // to look at the pictures
		_ = json.Unmarshal(real, &h.Icons)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/websocket", h.socket)
	mux.HandleFunc("/api/camera_proxy/", h.picture)
	mux.HandleFunc("/api/media_player_proxy/", h.picture)
	mux.HandleFunc("/static/mdi/iconMetadata.json", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"parts":[{"file":"a"},{"start":"m","file":"m"}]}`)
	})
	mux.HandleFunc("/static/mdi/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("the token went along with an icon")
		}
		out := map[string]string{}
		for name, path := range h.Icons {
			if plain := name[4:]; (plain >= "m") == strings.HasSuffix(r.URL.Path, "/m.json") {
				out[plain] = path
			}
		}
		_ = json.NewEncoder(w).Encode(out)
	})
	h.srv = httptest.NewServer(mux)
	t.Cleanup(h.srv.Close)
	return h
}

func (h *home) live(t testing.TB) *Live {
	l := &Live{URL: "ws" + strings.TrimPrefix(h.srv.URL, "http") + "/api/websocket", REST: h.srv.URL + "/api", Token: token}
	go l.Run(t.Context())
	return l
}

func (h *home) picture(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	h.asked[r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]]++
	h.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+token {
		http.Error(w, "no", http.StatusUnauthorized)
		return
	}
	m := image.NewRGBA(image.Rect(0, 0, 400, 300))
	draw.Draw(m, m.Rect, &image.Uniform{color.RGBA{40, 120, 200, 255}}, image.Point{}, draw.Src)
	draw.Draw(m, image.Rect(100, 60, 300, 240), &image.Uniform{color.RGBA{230, 170, 60, 255}}, image.Point{}, draw.Src)
	var b bytes.Buffer
	_ = png.Encode(&b, m)
	_, _ = w.Write(b.Bytes())
}

func (h *home) all() map[string]any {
	out := map[string]any{}
	for id, t := range h.Things {
		out[id] = map[string]any{"s": t.S, "a": t.A}
	}
	return out
}

func (h *home) socket(w http.ResponseWriter, r *http.Request) {
	c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer c.Close()
	line := &homeLine{c: c}
	line.write(map[string]string{"type": "auth_required"})
	var hello map[string]string
	if c.ReadJSON(&hello) != nil || hello["access_token"] != token {
		line.write(map[string]string{"type": "auth_invalid"})
		return
	}
	line.write(map[string]string{"type": "auth_ok"})
	last := 0
	for {
		var q map[string]any
		if c.ReadJSON(&q) != nil {
			h.mu.Lock()
			delete(h.lines, c)
			h.mu.Unlock()
			return
		}
		n := int(q["id"].(float64))
		if n <= last {
			line.write(map[string]any{"id": n, "type": "result", "success": false, "error": map[string]string{"message": "Identifier values have to increase."}})
			continue
		}
		last = n
		if q["type"] == "ping" {
			line.write(map[string]any{"id": n, "type": "pong"})
			continue
		}
		is, err := h.answer(q)
		if err != nil {
			line.write(map[string]any{"id": n, "type": "result", "success": false, "error": map[string]string{"message": err.Error()}})
			continue
		}
		h.mu.Lock()
		line.write(map[string]any{"id": n, "type": "result", "success": true, "result": is})
		if q["type"] == "subscribe_entities" {
			line.sub = n
			h.lines[c] = line
			line.write(map[string]any{"id": n, "type": "event", "event": map[string]any{"a": h.all()}})
		}
		h.mu.Unlock()
	}
}

func (h *home) answer(q map[string]any) (any, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch q["type"] {
	case "config/area_registry/list":
		out := []any{}
		for _, id := range sorted(h.Areas) {
			out = append(out, map[string]any{"area_id": id, "name": h.Areas[id], "floor_id": "low"})
		}
		return out, nil
	case "config/floor_registry/list":
		return []any{map[string]any{"floor_id": "low", "name": "Downstairs"}}, nil
	case "config/device_registry/list":
		return []any{map[string]any{"id": "d1", "area_id": "shop"}}, nil
	case "config/entity_registry/list_for_display":
		out := []any{}
		for _, id := range sorted(h.Things) {
			row := map[string]any{"ei": id, "ai": h.Things[id].Area}
			if id == "fan.shop_thing_1" { // it is in the room its device is in
				row = map[string]any{"ei": id, "di": "d1"}
			}
			out = append(out, row)
		}
		return map[string]any{"entity_categories": map[string]string{"0": "config", "1": "diagnostic"}, "entities": out}, nil
	case "get_config":
		return map[string]any{"country": "US", "time_zone": "America/New_York"}, nil
	case "subscribe_events", "subscribe_entities":
		return nil, nil
	case "history/history_during_period":
		out := map[string]any{}
		now := float64(time.Now().Unix())
		for i, id := range q["entity_ids"].([]any) {
			var rows []any
			for k := range 25 {
				at := now - 86400 + float64(k)*3600
				a := map[string]any{}
				if domain(id.(string)) == "climate" {
					a = map[string]any{"current_temperature": 66 + i + k%4, "temperature": 68, "hvac_action": []string{"idle", "heating"}[k%2]}
				}
				rows = append(rows, map[string]any{"s": fmt.Sprint(64 + i + k%5), "a": a, "lu": at})
			}
			out[id.(string)] = rows
		}
		return out, nil
	case "call_service":
		id := q["target"].(map[string]any)["entity_id"].([]any)
		action := fmt.Sprint(q["domain"], ".", q["service"])
		data := q["service_data"].(map[string]any)
		switch action {
		case "weather.get_forecasts":
			var rows []any
			for k := range 30 {
				at := time.Now().UTC().Add(time.Duration(k) * time.Hour)
				row := map[string]any{"datetime": at.Format(time.RFC3339), "condition": []string{"cloudy", "rainy", "sunny", "partlycloudy"}[k%4], "temperature": 40 + k%9, "precipitation_probability": k * 3}
				if data["type"] == "daily" {
					at = time.Now().UTC().AddDate(0, 0, k)
					row["datetime"], row["templow"] = at.Format(time.RFC3339), 30+k%7
				}
				rows = append(rows, row)
			}
			return map[string]any{"response": map[string]any{id[0].(string): map[string]any{"forecast": rows}}}, nil
		case "calendar.get_events":
			loc, _ := time.LoadLocation("America/New_York")
			now := time.Now().In(loc)
			at := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }
			out := map[string]any{}
			for i, one := range id {
				out[one.(string)] = map[string]any{"events": []any{
					map[string]any{"start": at(-time.Hour), "end": at(time.Hour), "summary": fmt.Sprint("Under way ", i+1)},
					map[string]any{"start": at(-3 * time.Hour), "end": at(-time.Hour), "summary": "Over"},
					map[string]any{"start": now.AddDate(0, 0, 1).Format("2006-01-02"), "end": now.AddDate(0, 0, 2).Format("2006-01-02"), "summary": "A whole day"},
					map[string]any{"start": at(49 * time.Hour), "end": at(50 * time.Hour), "summary": "Piano lesson with a long name that goes on for a while"},
				}}
			}
			return map[string]any{"response": out}, nil
		}
		raw, _ := json.Marshal(data)
		h.calls = append(h.calls, fmt.Sprint(action, " ", string(raw), " ", id))
		if action == h.refuse {
			return nil, fmt.Errorf("it is stuck")
		}
		return map[string]any{"context": nil}, nil
	}
	return nil, fmt.Errorf("Unknown command.")
}

// becomes changes a thing, as Home Assistant tells of it. With s "" it is taken away.
func (h *home) becomes(id, s string, a map[string]any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	e := map[string]any{"r": []string{id}}
	if s == "" {
		delete(h.Things, id)
	} else {
		t, had := h.Things[id]
		t.S, t.A = s, maps.Clone(t.A)
		if t.A == nil {
			t.A = map[string]any{}
		}
		maps.Copy(t.A, a)
		h.Things[id] = t
		if e = map[string]any{"c": map[string]any{id: map[string]any{"+": map[string]any{"s": s, "a": a}}}}; !had {
			e = map[string]any{"a": map[string]any{id: map[string]any{"s": s, "a": a}}}
		}
	}
	for _, l := range h.lines {
		l.write(map[string]any{"id": l.sub, "type": "event", "event": e})
	}
}

func (h *home) called() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.calls)
}

func (h *home) hangUp() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.lines {
		c.Close()
	}
}

// soon waits for something to be so.
func soon(t testing.TB, what string, is func() bool) {
	t.Helper()
	for until := time.Now().Add(8 * time.Second); !is(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(until) {
			t.Fatal("it never was so: " + what)
		}
	}
}

func openBook(t testing.TB, h *home) *Book {
	t.Helper()
	l := h.live(t)
	b, err := Open(t.TempDir(), l)
	if err != nil {
		t.Fatal(err)
	}
	soon(t, "the house is known", func() bool { up, _, _, _, _ := l.glance(); return up && l.known() })
	return b
}
