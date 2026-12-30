package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bruhautomation/openigor/internal/settings"
)

func TestMany(t *testing.T) {
	set, err := settings.Open(t.TempDir(), func(w string) bool { return w == "ring" || w == "mic" })
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Set: set, Name: func() string { return "Hall" }, Up: func() bool { return true }, House: func() string { return "" }}
	if err := s.Setup(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	ask := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://10.0.0.2"+path, strings.NewReader(body))
		r.Header.Set("X-Igor-Key", s.key)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		return w
	}
	w := ask("POST", "/api/set", `{"set":{"lights.color":"#12AB34","lights.think":"wave","lights.idle":"nonsense","look.color":"blue"}}`)
	var bad map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &bad); err != nil || w.Code != http.StatusOK {
		t.Fatal(w.Code, w.Body, err)
	}
	if len(bad) != 2 || bad["lights.idle"] == "" || bad["look.color"] == "" {
		t.Errorf("what went wrong: %v", bad)
	}
	if set.Str("lights.color") != "#12ab34" || set.Str("lights.think") != "wave" {
		t.Error("what was right was not taken")
	}
	var some, all State
	_ = json.Unmarshal(ask("GET", "/api/state", "").Body.Bytes(), &some)
	_ = json.Unmarshal(ask("GET", "/api/state?all=1", "").Body.Bytes(), &all)
	count := func(s State) (n int) {
		for _, g := range s.Groups {
			n += len(g.Settings)
		}
		return n
	}
	if count(some) == 0 || count(all) <= count(some) || all.Name != "Hall" {
		t.Errorf("%d settings, and %d of all", count(some), count(all))
	}
	for _, g := range all.Groups {
		for _, d := range g.Settings {
			if strings.HasPrefix(d.Key, "clock.") || d.Key == "sound.click" || d.Key == "voice.words" {
				t.Errorf("%s makes no sense without a screen", d.Key)
			}
		}
	}
}
