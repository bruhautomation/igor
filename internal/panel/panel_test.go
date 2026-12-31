package panel

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gorilla/websocket"

	"github.com/bruhautomation/openigor/internal/settings"
	"github.com/bruhautomation/openigor/internal/web"
)

// device is a real settings page of a device that has this hardware.
func device(t *testing.T, name string, has ...string) (*settings.Store, *web.Server, *httptest.Server) {
	t.Helper()
	set, err := settings.Open(t.TempDir(), func(w string) bool { return strings.Contains(strings.Join(has, " "), w) })
	if err != nil {
		t.Fatal(err)
	}
	s := &web.Server{Set: set, Name: func() string { return name }, Up: func() bool { return true }, House: func() string { return "" }}
	if err := s.Setup(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	h := httptest.NewServer(s.Handler())
	t.Cleanup(h.Close)
	return set, s, h
}

func TestPanel(t *testing.T) {
	ring, rs, rh := device(t, "Hall", "ring", "mic", "speaker")
	glass, gs, gh := device(t, "Lab", "screen", "mic", "speaker")
	_, _, wrong := device(t, "Attic", "ring")
	at := func(h *httptest.Server) string { return strings.TrimPrefix(h.URL, "http://") }
	p := &Panel{Dir: t.TempDir(), From: "172.30.32.2", Find: func(context.Context) ([]Found, error) {
		return []Found{{ID: "a", Name: "Hall", Address: at(rh), Code: rs.Code()}, {ID: "b", Name: "Lab", Address: at(gh), Code: gs.Code()},
			{ID: "c", Name: "Attic", Address: at(wrong), Code: "no"}, {ID: "d", Name: "Old", Address: at(wrong)}, {ID: "e", Name: "Bad", Address: "example.com", Code: "1"}}, nil
	}}
	if err := p.Setup(); err != nil {
		t.Fatal(err)
	}
	ask := func(from, method, path, body string, to any) int {
		r := httptest.NewRequest(method, "http://ha"+path, strings.NewReader(body))
		r.RemoteAddr = from + ":5"
		r.Header.Set("X-Igor", "1")
		w := httptest.NewRecorder()
		p.Handler().ServeHTTP(w, r)
		if to != nil {
			if err := json.Unmarshal(w.Body.Bytes(), to); err != nil {
				t.Fatalf("%s: %v: %s", path, err, w.Body)
			}
		}
		return w.Code
	}
	const ha = "172.30.32.2"
	if c := ask("172.30.33.7", "GET", "/api/devices", "", nil); c != http.StatusForbidden {
		t.Errorf("another app got %d", c)
	}
	var all struct{ Devices []one }
	ask(ha, "GET", "/api/devices", "", &all)
	if len(all.Devices) != 5 || all.Devices[0].Is == nil || all.Devices[1].Is == nil {
		t.Fatalf("%+v", all)
	}
	for _, d := range all.Devices[2:] {
		if d.Is != nil || d.Problem == "" {
			t.Errorf("%s was let in", d.Name)
		}
	}
	if !strings.Contains(all.Devices[3].Problem, "too old") {
		t.Error(all.Devices[3].Problem)
	}
	var got map[string]result
	ask(ha, "POST", "/api/apply", `{"devices":{"a":{"lights.color":"pink","voice.sense":"high","sound.duck":"loud"},"b":{"look.color":"#102030","voice.sense":"high"},"z":{"voice.sense":"high"}}}`, &got)
	if ring.Str("lights.color") != "pink" || ring.Str("voice.sense") != "high" || glass.Str("look.color") != "#102030" || glass.Str("voice.sense") != "high" {
		t.Error("the settings did not arrive")
	}
	if got["b"].Problem != "" || len(got["b"].Bad) != 0 || len(got["a"].Bad) != 1 || got["z"].Problem == "" {
		t.Errorf("%+v", got)
	}
	// Signing in begins here, and goes on at Home Assistant's own page.
	r := httptest.NewRequest("POST", "http://ha/api/signin/b", strings.NewReader(`{"url":"http://ha.local:8123"}`))
	r.RemoteAddr = ha + ":5"
	r.Header.Set("X-Igor", "1")
	w := httptest.NewRecorder()
	p.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusOK || !strings.HasPrefix(w.Body.String(), "http://ha.local:8123/auth/authorize?") {
		t.Errorf("%d: %s", w.Code, w.Body)
	}
	if c := ask(ha, "POST", "/api/signin/z", `{"url":"http://ha.local:8123"}`, nil); c != http.StatusNotFound {
		t.Errorf("a device there is not: %d", c)
	}
	// It is let in once, and stays so when the device starts again with another code.
	if err := rs.Setup(rs.Set.Dir()); err != nil {
		t.Fatal(err)
	}
	again := &Panel{Dir: p.Dir}
	if err := again.Setup(); err != nil || again.kept.Keys["a"] == "" {
		t.Errorf("not kept: %+v %v", again.kept, err)
	}
	var frames [][12][3]uint8
	ask(ha, "POST", "/api/ring", `{"set":{"lights.color":"#ff0000","lights.think":"steady","lights.bright":100},"show":"think"}`, &frames)
	if len(frames) < 100 || frames[0][3] != [3]uint8{255, 0, 0} {
		t.Errorf("%d pictures, the first %v", len(frames), frames[0])
	}
}

func TestFind(t *testing.T) {
	answers := map[string]string{
		"config/device_registry/list": `[{"id":"1","manufacturer":"OpenIgor","name":"dot","name_by_user":"Hall","area_id":"up","primary_config_entry":"e1","connections":[["mac","AA:00:00:00:00:01"]]},{"id":"2","manufacturer":"Other","name":"x"},{"id":"3","manufacturer":"OpenIgor","name":"gone","disabled_by":"user"},{"id":"4","manufacturer":"OpenIgor","name":"OpenIgor","entry_type":"service"},{"id":"5","manufacturer":"OpenIgor","name":"the first one as a player in Music Assistant"}]`,
		"config/entity_registry/list": `[{"entity_id":"sensor.hall_code","unique_id":"AA-sensor-settings_code","device_id":"1","platform":"esphome"},{"entity_id":"sensor.hall_ip_address","unique_id":"x","device_id":"1"},{"entity_id":"sensor.y_ip_address","unique_id":"y","device_id":"2"},{"entity_id":"select.hall_assistant_2","unique_id":"AA-pipeline_2","device_id":"1","platform":"esphome"},{"entity_id":"media_player.hall_2","unique_id":"z","device_id":"5","platform":"music_assistant"}]`,
		"config/area_registry/list":   `[{"area_id":"up","name":"Upstairs"}]`,
		"get_states":                  `[{"entity_id":"sensor.hall_code","state":"012345"},{"entity_id":"sensor.hall_ip_address","state":"10.1.2.3"},{"entity_id":"select.hall_assistant_2","state":"Butler","attributes":{"options":["preferred","Butler"]}}]`,
	}
	h := httptest.NewServer(homeAssistant(answers))
	defer h.Close()
	u := "ws" + strings.TrimPrefix(h.URL, "http")
	got, err := House{URL: u, Token: "good"}.Find(context.Background())
	if err != nil || len(got) != 1 || !reflect.DeepEqual(got[0], Found{"1", "Hall", "Upstairs", "10.1.2.3", "012345", "up", map[string]Pick{agent2: {"select.hall_assistant_2", "Butler", []string{"preferred", "Butler"}}}, "aa0000000001", "e1"}) {
		t.Errorf("%+v %v", got, err)
	}
	if _, err := (House{URL: u, Token: "bad"}).Find(context.Background()); err == nil {
		t.Error("let in with a bad token")
	}
}

// homeAssistant is as much of Home Assistant as the panel talks to.
func homeAssistant(answers map[string]string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		_ = c.WriteJSON(map[string]string{"type": "auth_required"})
		var a struct {
			Token string `json:"access_token"`
		}
		_ = c.ReadJSON(&a)
		if a.Token != "good" {
			_ = c.WriteJSON(map[string]string{"type": "auth_invalid"})
			return
		}
		_ = c.WriteJSON(map[string]string{"type": "auth_ok"})
		for {
			var q struct {
				ID   int
				Type string
			}
			if c.ReadJSON(&q) != nil {
				return
			}
			_ = c.WriteJSON(map[string]any{"id": q.ID, "type": "result", "success": true, "result": json.RawMessage(answers[q.Type])})
			if strings.Contains(q.Type, "subscribe") {
				_ = c.WriteJSON(map[string]any{"id": q.ID, "type": "event", "event": json.RawMessage(answers["event"])})
			}
		}
	}
}

func TestAdd(t *testing.T) {
	was := `[{"id":"1","connections":[["mac","aa:00:00:00:00:01"]]}]`
	answers := map[string]string{
		"config/area_registry/list":     `[{"area_id":"den","name":"Den"}]`,
		"config/device_registry/list":   was,
		"config/device_registry/update": `{}`,
		"zeroconf/subscribe_discovery":  `null`,
		"config_entries/flow/progress":  `[{"flow_id":"f2","handler":"esphome","context":{"unique_id":"aa:00:00:00:00:02"}}]`,
		"event": `{"add":[
			{"name":"hall._esphomelib._tcp.local.","type":"_esphomelib._tcp.local.","ip_addresses":["10.0.0.1"],"properties":{"mac":"aa0000000001","platform":"OpenIgor"}},
			{"name":"dot._esphomelib._tcp.local.","type":"_esphomelib._tcp.local.","ip_addresses":["fe80::1","10.0.0.2"],"properties":{"mac":"aa0000000002","platform":"OpenIgor","friendly_name":"Dot","board":"Echo"}},
			{"name":"plug._esphomelib._tcp.local.","type":"_esphomelib._tcp.local.","ip_addresses":["10.0.0.3"],"properties":{"mac":"aa0000000003","platform":"ESP32"}},
			{"name":"pad._esphomelib._tcp.local.","type":"_esphomelib._tcp.local.","ip_addresses":["10.0.0.4"],"properties":{"mac":"aa0000000004","platform":"OpenIgor"}}]}`,
	}
	var asked []string
	mux := http.NewServeMux()
	mux.Handle("/ws", homeAssistant(answers))
	mux.HandleFunc("POST /config/config_entries/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer good" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		b, _ := io.ReadAll(r.Body)
		asked = append(asked, strings.TrimPrefix(r.URL.Path, "/config/config_entries/")+string(b))
		if r.URL.Path == "/config/config_entries/flow" {
			_, _ = w.Write([]byte(`{"type":"form","flow_id":"f4","step_id":"user","errors":{}}`))
			return
		}
		answers["config/device_registry/list"] = `[{"id":"2","connections":[["mac","aa:00:00:00:00:02"]]}]`
		_, _ = w.Write([]byte(`{"type":"create_entry","result":{"entry_id":"e"}}`))
	})
	s := httptest.NewServer(mux)
	defer s.Close()
	h := House{URL: "ws" + strings.TrimPrefix(s.URL, "http") + "/ws", REST: s.URL, Token: "good"}
	all, rooms, err := h.New(context.Background())
	if err != nil || len(all) != 2 || all[0] != (New{"aa0000000002", "Dot", "10.0.0.2", "Echo", "f2"}) || all[1].Name != "pad" || len(rooms) != 1 {
		t.Fatalf("%+v %+v %v", all, rooms, err)
	}
	if err := h.Add(context.Background(), "aa0000000002", "den", false); err != nil {
		t.Error(err)
	}
	answers["config/device_registry/list"] = was
	if err := h.Add(context.Background(), "aa0000000004", "", false); err != nil {
		t.Error(err)
	}
	if got := strings.Join(asked, " "); got != `flow/f2{} flow{"handler":"esphome"} flow/f4{"host":"10.0.0.4","port":6053}` {
		t.Error(got)
	}
	answers["config/device_registry/list"] = was
	if h.Add(context.Background(), "aa0000000001", "", false) == nil {
		t.Error("one that is there already was added")
	}
}
