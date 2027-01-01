package panel

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/ha"
	"github.com/bruhautomation/openigor/internal/pages"
	"github.com/bruhautomation/openigor/internal/settings"
	"github.com/bruhautomation/openigor/internal/web"
)

func ask(h http.Handler, method, path, body string, to any) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://ha"+path, strings.NewReader(body))
	r.Header.Set("X-Igor", "1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if to != nil {
		_ = json.Unmarshal(w.Body.Bytes(), to)
	}
	return w
}

// A device whose key Home Assistant lost is added again: by itself when the app was in it before, and
// otherwise once somebody shows that it is theirs. Nobody ever types a key.
func TestAddAgain(t *testing.T) {
	for _, how := range []string{"known", "code", "button"} {
		t.Run(how, func(t *testing.T) {
			dir := t.TempDir()
			set, err := settings.Open(dir, func(string) bool { return false })
			if err != nil {
				t.Fatal(err)
			}
			forgot := 0
			s := &web.Server{Set: set, Name: func() string { return "Dot" }, Up: func() bool { return false }, House: func() string { return "" }, Forget: func() error { forgot++; return nil }}
			if how == "button" {
				s.Press = &web.Press{Show: func(bool) {}}
			}
			if err := s.Setup(dir); err != nil {
				t.Fatal(err)
			}
			d := httptest.NewServer(s.Handler())
			defer d.Close()
			n := New{ID: "aa0000000002", Name: "Dot", Address: strings.TrimPrefix(d.URL, "http://")}
			added := ""
			p := &Panel{Dir: t.TempDir(), pause: time.Millisecond,
				New: func(context.Context) ([]New, []Room, error) { return []New{n}, nil, nil },
				Add: func(_ context.Context, id, room string, afresh bool) error {
					if forgot == 0 || !afresh {
						return ErrLocked
					}
					added = id + " " + room
					return nil
				}}
			if err := p.Setup(); err != nil {
				t.Fatal(err)
			}
			h := p.Handler()
			if how == "known" { // it was in Home Assistant once, and the app was let in
				f := Found{ID: "old", MAC: n.ID, Address: n.Address, Code: s.Code()}
				if _, err := p.ask(context.Background(), f, "GET", "/api/state", nil); err != nil {
					t.Fatal(err)
				}
				p.own([]Found{f})
				again := &Panel{Dir: p.Dir}
				if err := again.Setup(); err != nil || again.kept.Mine[n.ID] == "" {
					t.Fatal("not kept", err)
				}
				if w := ask(h, "POST", "/api/add", `{"id":"aa0000000002","room":"den"}`, nil); w.Code != 200 || added != "aa0000000002 den" {
					t.Fatal(w.Code, w.Body.String(), added)
				}
				return
			}
			var is asked
			if w := ask(h, "POST", "/api/add", `{"id":"aa0000000002","room":"den"}`, &is); w.Code != http.StatusLocked || is.Needs != how || forgot > 0 {
				t.Fatal(w.Code, is, forgot)
			}
			if how == "code" {
				if w := ask(h, "POST", "/api/add", `{"id":"aa0000000002","code":"wrong"}`, &is); w.Code != http.StatusLocked || is.Why == "" || forgot > 0 {
					t.Fatal(w.Code, is, forgot)
				}
				if w := ask(h, "POST", "/api/add", `{"id":"aa0000000002","room":"den","code":"`+s.Code()+`"}`, nil); w.Code != 200 || forgot != 1 {
					t.Fatal(w.Code, w.Body.String(), forgot)
				}
				if p.kept.Mine[n.ID] == "" || p.kept.Keys["mac:"+n.ID] != "" {
					t.Error("what lets the app in is not kept where it stays")
				}
			} else {
				if ask(h, "GET", "/api/mine/aa0000000002", "", &is); is.State != "waiting" {
					t.Fatal(is)
				}
				if !s.Press.Pressed() || s.Press.Pressed() {
					t.Fatal("one press counts once, while it waits")
				}
				_ = s.Forget()
				if ask(h, "GET", "/api/mine/aa0000000002", "", &is); is.State != "done" {
					t.Fatal(is)
				}
				if w := ask(h, "POST", "/api/add", `{"id":"aa0000000002","room":"den","held":true}`, nil); w.Code != 200 {
					t.Fatal(w.Code, w.Body.String())
				}
			}
			if added != "aa0000000002 den" {
				t.Error(added)
			}
		})
	}
}

func TestLocked(t *testing.T) {
	answers := map[string]string{"config/area_registry/list": `[]`, "config/device_registry/list": `[]`, "zeroconf/subscribe_discovery": `null`, "esphome/get_encryption_key": `{"encryption_key":"k"}`,
		"config_entries/flow/progress": `[{"flow_id":"f2","handler":"esphome","step_id":"encryption_key","context":{"unique_id":"aa:00:00:00:00:02"}}]`,
		"event":                        `{"add":[{"name":"dot._esphomelib._tcp.local.","type":"_esphomelib._tcp.local.","ip_addresses":["10.0.0.2"],"properties":{"mac":"aa0000000002","platform":"OpenIgor"}}]}`}
	posts := 0
	mux := http.NewServeMux()
	mux.Handle("/ws", homeAssistant(answers))
	mux.HandleFunc("POST /config/", func(w http.ResponseWriter, r *http.Request) {
		if posts++; strings.HasSuffix(r.URL.Path, "f2") {
			t.Error("a dialog that waits for a key was used")
		}
		step := "user"
		if posts > 1 {
			step = "encryption_key"
		}
		_, _ = w.Write([]byte(`{"type":"form","flow_id":"f4","step_id":"` + step + `","errors":{}}`))
	})
	s := httptest.NewServer(mux)
	defer s.Close()
	h := House{URL: "ws" + strings.TrimPrefix(s.URL, "http") + "/ws", REST: s.URL, Token: "good"}
	if err := h.Add(context.Background(), "aa0000000002", "", false); !errors.Is(err, ErrLocked) || posts != 2 {
		t.Error(err, posts)
	}
	if k, err := h.Key(context.Background(), "e"); err != nil || k != "k" {
		t.Error(k, err)
	}
}

func TestMay(t *testing.T) {
	for q, want := range map[string]bool{
		`{"type":"get_config"}`:                                                                       true,
		`{"type":"get_config","x":1}`:                                                                 false,
		`{"type":"subscribe_entities","entity_ids":["weather.home"]}`:                                 true,
		`{"type":"subscribe_entities"}`:                                                               false,
		`{"type":"subscribe_entities","entity_ids":[]}`:                                               false,
		`{"type":"subscribe_entities","entity_ids":["weather.a","lock.b"]}`:                           false,
		`{"type":"config/device_registry/update","device_id":"me","name_by_user":"x","area_id":null}`: true,
		`{"type":"config/device_registry/update","device_id":"you","name_by_user":"x"}`:               false,
		`{"type":"config/device_registry/update","device_id":"me","disabled_by":"user"}`:              false,
		`{"type":"call_service","domain":"calendar","service":"get_events","return_response":true,"target":{"entity_id":"calendar.a"},"service_data":{}}`: true,
		`{"type":"call_service","domain":"lock","service":"unlock","target":{"entity_id":"lock.a"}}`:                                                      false,
		`{"type":"call_service","domain":"calendar","service":"get_events","target":{"entity_id":"lock.a"}}`:                                              false,
		`{"type":"auth/long_lived_access_token"}`: false,
		`{}`: false,
	} {
		var m map[string]json.RawMessage
		if err := json.Unmarshal([]byte(q), &m); err != nil {
			t.Fatal(err)
		}
		if may(m, "me") != want {
			t.Error(q, !want)
		}
	}
	if got := string(playing(json.RawMessage(`[{"entity_id":"camera.a","attributes":{"access_token":"s"}},{"entity_id":"media_player.b","state":"on"}]`))); got != `[{"entity_id":"media_player.b","state":"on"}]` {
		t.Error(got)
	}
}

// The device's own code, at the app, at Home Assistant.
func TestLine(t *testing.T) {
	answers := map[string]string{"get_config": `{"time_zone":"Europe/Paris"}`, "config/area_registry/list": `[{"area_id":"den","name":"Den"}]`, "config/entity_registry/get_entries": `{}`,
		"media_source/resolve_media": `{"url":"/media/local/a.jpg?authSig=s"}`, "event": `null`}
	mux := http.NewServeMux()
	mux.Handle("/ws", homeAssistant(answers))
	mux.HandleFunc("GET /api/calendars", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer good" {
			t.Error("Home Assistant was asked without the app's token")
		}
		_, _ = w.Write([]byte(`[{"entity_id":"calendar.a","name":"A"}]`))
	})
	mux.HandleFunc("GET /media/local/a.jpg", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.URL.RawQuery != "authSig=s" {
			t.Error("a signed address was asked for as something else", r.Header, r.URL)
		}
		_, _ = w.Write([]byte("photo"))
	})
	s := httptest.NewServer(mux)
	defer s.Close()
	shelf, err := pages.Open(t.TempDir(), &pages.Live{})
	if err != nil {
		t.Fatal(err)
	}
	p := &Panel{Dir: t.TempDir(), Pages: shelf}
	key := p.Pages.Key("dot-000001")
	app := httptest.NewServer(p.Line(House{URL: "ws" + strings.TrimPrefix(s.URL, "http") + "/ws", REST: s.URL + "/api", Core: s.URL, Token: "good"}))
	defer app.Close()
	dir := t.TempDir()
	c := ha.NewClient(dir)
	up := make(chan bool, 4)
	c.Up = func(is bool) { up <- is }
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	go c.Run(ctx)
	if err := c.Given(app.URL+"/line", key); err != nil || !c.Through() {
		t.Fatal(err)
	}
	select {
	case <-up:
	case <-ctx.Done():
		t.Fatal("no line")
	}
	if z := c.Zone(ctx); z != "Europe/Paris" {
		t.Error("zone", z)
	}
	if r, err := c.Rooms(ctx); err != nil || len(r) != 1 {
		t.Error(r, err)
	}
	if all, err := c.Calendars(ctx); err != nil || len(all) != 1 {
		t.Error(all, err)
	}
	if b, err := c.Fetch(ctx, "media-source://media_source/local/a.jpg"); err != nil || string(b) != "photo" {
		t.Error(string(b), err)
	}
	if _, err := c.Call(ctx, map[string]any{"type": "config/auth/list"}, nil); err == nil {
		t.Error("anything is passed on")
	}
	for _, at := range []string{"/line/api/calendars", "/line/wrong/media/local/a.jpg", "/line/" + key + "/auth/authorize"} {
		if r, err := http.Get(app.URL + at); err != nil || r.StatusCode < 400 {
			t.Error(at, "is open", err)
		}
	}
	if !ha.NewClient(dir).Through() {
		t.Error("it is not kept")
	}
	if err := c.Given("", ""); err != nil || c.Base() != "" {
		t.Error("it cannot be taken back", err)
	}
}
