package panel

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gorilla/websocket"

	"github.com/bruhautomation/igor/internal/web"
)

// A device nobody connects to says where it is. Home Assistant is sent to one it knows, when that proves who it is.
func TestHere(t *testing.T) {
	type sent struct {
		New
		proved bool
	}
	var got []sent
	knows := true
	p := &Panel{Dir: t.TempDir()}
	if err := p.Setup(); err != nil {
		t.Fatal(err)
	}
	k := &Knocks{}
	h := p.Here(k, func(_ context.Context, n New, proved bool) (bool, error) {
		got = append(got, sent{n, proved})
		return knows, nil
	})
	say := func(remote string, q web.Knock) (int, string) {
		b, _ := json.Marshal(q)
		r := httptest.NewRequest("POST", "http://ha/here", strings.NewReader(string(b)))
		r.RemoteAddr = remote
		r.Header.Set("X-Igor", "1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var a struct{ Is string }
		_ = json.Unmarshal(w.Body.Bytes(), &a)
		return w.Code, a.Is
	}
	once := func() string {
		var a struct{ Once string }
		ask(h, "GET", "/here", "", &a)
		return a.Once
	}
	q := web.Knock{MAC: "AA:00:00:00:00:01", Name: "Hall", Model: "Test", Address: "192.0.2.7", Once: once()}
	q.Proof = q.Prove(p.kept.Kin)
	if c, is := say("192.0.2.7:5000", q); c != 200 || is != web.Known || len(got) != 1 || !got[0].proved || got[0].Address != "192.0.2.7" || got[0].ID != "aa0000000001" {
		t.Fatalf("%d %s: %+v", c, is, got)
	}
	if _, is := say("192.0.2.7:5000", q); is != web.Later || len(got) != 1 {
		t.Errorf("asked again at once: %s %d", is, len(got))
	}
	// What proved it once proves nothing later, and neither does another address or key.
	for i, f := range []func(*web.Knock){
		func(q *web.Knock) {},
		func(q *web.Knock) { q.Once = once() },
		func(q *web.Knock) { q.Once = once(); q.Proof = q.Prove("other") },
		func(q *web.Knock) { q.Once = once(); q.Proof = "" },
	} {
		x := q
		x.MAC = "AA:00:00:00:01:0" + string(rune('0'+i))
		x.Proof = q.Proof
		f(&x)
		if say("192.0.2.7:5000", x); got[len(got)-1].proved {
			t.Errorf("%d: that proved it", i)
		}
	}
	// It is where it asks from, whatever it says; only Docker's own address says nothing.
	knows = false
	for _, c := range []struct{ remote, says, is string }{
		{"192.0.2.9:1", "192.0.2.10", "192.0.2.9"}, {"172.30.32.1:1", "192.0.2.10", "192.0.2.10"}, {"172.30.32.1:1", "127.0.0.1", ""}, {"127.0.0.1:1", "x", ""}, {"[::1]:1", "169.254.1.1", ""},
	} {
		n := len(got)
		code, is := say(c.remote, web.Knock{MAC: "AA:00:00:00:02:01", Name: c.is, Address: c.says})
		if (c.is == "") != (code == 400) || c.is != "" && (is != web.Unknown && is != web.Later) || len(got) > n && got[n].Address != c.is {
			t.Errorf("%v: %d %s", c, code, is)
		}
		k.mu.Lock()
		delete(k.all, "aa0000000201")
		k.mu.Unlock()
	}
	if c, _ := say("192.0.2.7:1", web.Knock{MAC: "no"}); c != 400 {
		t.Error("that is no device")
	}
	for i := range 200 {
		k.heard(New{ID: string(rune(1000 + i))})
	}
	if n := len(k.near()); n != callers {
		t.Errorf("%d of them", n)
	}
}

// returning is a Home Assistant that knows one device, at another address.
func returning(t *testing.T, step2 string) (House, *[]string) {
	var asked []string
	answers := map[string]string{"config_entries/get": `[{"entry_id":"e1"}]`, "esphome/get_encryption_key": `{"encryption_key":"k"}`, "config/area_registry/list": `[]`, "config_entries/flow/progress": `[]`, "zeroconf/subscribe_discovery": `null`,
		"config/device_registry/list": `[{"id":"0","config_entries":["net"],"connections":[["mac","aa:00:00:00:00:09"]]},{"id":"1","config_entries":["net","e1"],"primary_config_entry":"net","connections":[["mac","aa:00:00:00:00:01"]]}]`}
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		_ = c.WriteJSON(map[string]string{"type": "auth_required"})
		var q map[string]any
		_ = c.ReadJSON(&q)
		_ = c.WriteJSON(map[string]string{"type": "auth_ok"})
		for c.ReadJSON(&q) == nil {
			b := json.RawMessage(answers[q["type"].(string)])
			_ = c.WriteJSON(map[string]any{"id": q["id"], "type": "result", "success": true, "result": b})
			if q["type"] == "zeroconf/subscribe_discovery" {
				_ = c.WriteJSON(map[string]any{"id": q["id"], "type": "event", "event": map[string]any{}})
			}
		}
	})
	mux.HandleFunc("/config/config_entries/", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		asked = append(asked, r.Method+" "+strings.TrimPrefix(r.URL.Path, "/config/config_entries/")+" "+string(b))
		switch {
		case r.URL.Path == "/config/config_entries/flow":
			_, _ = io.WriteString(w, `{"type":"form","flow_id":"f1","step_id":"user"}`)
		case strings.Contains(string(b), "noise_psk"):
			_, _ = io.WriteString(w, `{"type":"abort","flow_id":"f1","reason":"already_configured_updates"}`)
		case strings.HasPrefix(r.URL.Path, "/config/config_entries/flow/"):
			_, _ = io.WriteString(w, step2)
		default:
			_, _ = io.WriteString(w, `{}`)
		}
	})
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return House{URL: "ws" + strings.TrimPrefix(s.URL, "http") + "/ws", REST: s.URL, Near: &Knocks{}}, &asked
}

func TestReturn(t *testing.T) {
	n := New{ID: "aa0000000001", Name: "Hall", Address: "192.0.2.7"}
	to := `POST flow/f1 {"host":"192.0.2.7","port":6053}`
	for _, c := range []struct {
		name, step string
		n          New
		proved     bool
		known, bad bool
		asked      []string
	}{
		{"its address is corrected", `{"type":"abort","reason":"already_configured_updates"}`, n, true, true, false, []string{`POST flow {"handler":"esphome"}`, to, `POST entry/e1/reload {}`}},
		{"with the key Home Assistant has", `{"type":"form","flow_id":"f1","step_id":"encryption_key"}`, n, true, true, false, []string{`POST flow {"handler":"esphome"}`, to, `POST flow/f1 {"noise_psk":"k"}`, `POST entry/e1/reload {}`}},
		{"it is not there", `{"type":"form","flow_id":"f1","step_id":"user","errors":{"base":"connection_error"}}`, n, true, true, true, []string{`POST flow {"handler":"esphome"}`, to, `DELETE flow/f1 `}},
		{"anybody could say that", "", n, false, true, false, nil},
		{"only the router knows it", "", New{ID: "aa0000000009"}, true, false, false, nil},
		{"nobody knows it", "", New{ID: "aa0000000008"}, true, false, false, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, asked := returning(t, c.step)
			known, err := h.Return(context.Background(), c.n, c.proved)
			if known != c.known || (err != nil) != c.bad || !slices.Equal(*asked, c.asked) {
				t.Errorf("%v %v %q", known, err, *asked)
			}
		})
	}
	// One that Home Assistant does not see can be added all the same; one it has is not offered.
	h, _ := returning(t, "")
	h.Near.heard(n)
	h.Near.heard(New{ID: "aa0000000009", Name: "New", Address: "192.0.2.9"})
	if all, _, err := h.New(context.Background()); err != nil || len(all) != 1 || all[0].Name != "New" {
		t.Errorf("%v %v", all, err)
	}
}
