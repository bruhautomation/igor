package panel

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bruhautomation/openigor/internal/pages"
)

func TestBrain(t *testing.T) {
	l, err := pages.Pretend("../pages/testdata/house.json")
	if err != nil {
		t.Fatal(err)
	}
	p := &Panel{Dir: t.TempDir(), Version: "1.2.3", Find: func(context.Context) ([]Found, error) { return nil, nil }}
	if p.Pages, err = pages.Open(p.Dir, l); err != nil {
		t.Fatal(err)
	}
	if err := p.Setup(); err != nil {
		t.Fatal(err)
	}
	var kept map[string]any // the app's options, as the Supervisor has them
	kept = map[string]any{"other": "stays"}
	super := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch r.Method + r.URL.Path {
		case "GET/addons/self/info":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"options": kept}})
		case "POST/addons/self/options":
			var q struct{ Options map[string]any }
			_ = json.NewDecoder(r.Body).Decode(&q)
			kept = q.Options
		}
	}))
	defer super.Close()
	s := httptest.NewServer(p.Brain())
	defer s.Close()
	ask := func(key, method, path, body string) (int, string, string) {
		r, _ := http.NewRequest(method, s.URL+path, strings.NewReader(body))
		if key != "" {
			r.Header.Set("Authorization", "Bearer "+key)
		}
		a, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer a.Body.Close()
		b, _ := io.ReadAll(a.Body)
		return a.StatusCode, string(b), a.Header.Get("Content-Type")
	}
	if n, _, _ := ask("", "GET", "/api/version", ""); n != 401 {
		t.Errorf("without any key: %d", n)
	}
	if err := p.Offer(context.Background(), super.URL, "tok"); err != nil {
		t.Fatal(err)
	}
	key, _ := kept["brain_key"].(string)
	if len(key) != 48 || kept["other"] != "stays" {
		t.Fatalf("the options are %v", kept)
	}
	for _, wrong := range []string{"", "x", key[:47]} {
		if n, b, _ := ask(wrong, "GET", "/api/devices", ""); n != 401 || !strings.Contains(b, `"error"`) {
			t.Errorf("key %q: %d %s", wrong, n, b)
		}
	}
	if n, b, _ := ask(key, "GET", "/api/guide", ""); n != 200 || !strings.Contains(b, "/api/panels/save") {
		t.Errorf("the guide: %d", n)
	}
	if n, _, _ := ask(key, "GET", "/", ""); n != 404 {
		t.Errorf("the page is not for other apps: %d", n)
	}
	text := "room: Den\npages:\n- name: Home\n  parts:\n  - {kind: key, at: [58, 98, 260, 130], name: Go, run: scene.den_mood_1}\n"
	q, _ := json.Marshal(map[string]any{"name": "Den", "text": text})
	n, b, _ := ask(key, "POST", "/api/panels/save", string(q))
	var is struct{ Panel pages.Panel }
	if _ = json.Unmarshal([]byte(b), &is); n != 200 || is.Panel.ID == "" {
		t.Fatalf("keeping a panel: %d %s", n, b)
	}
	id := `{"id":"` + is.Panel.ID + `"`
	if n, b, _ := ask(key, "POST", "/api/panels/text", id+"}"); n != 200 || !strings.Contains(b, "scene.den_mood_1") {
		t.Errorf("its text: %d %s", n, b)
	}
	if n, b, kind := ask(key, "POST", "/api/panels/picture", id+`,"page":1,"w":640,"h":400}`); n != 200 || kind != "image/png" || len(b) < 1000 {
		t.Errorf("its picture: %d %s %d bytes", n, kind, len(b))
	}
	if n, _, _ := ask(key, "POST", "/api/panels/give", id+`,"node":"den-1"}`); n != 200 {
		t.Errorf("giving it to a screen: %d", n)
	}
	if port, k := p.paged("den-1"); port != PagesPort || k == "" {
		t.Error("the screen is not let in to its panel")
	}
	if _, k := p.paged("den-2"); k != "" {
		t.Error("a screen without a panel has a key")
	}
	if n, b, _ := ask(key, "POST", "/api/panels/uses", id+"}"); n != 200 || strings.TrimSpace(b) != `["scene.den_mood_1"]` {
		t.Errorf("what it uses: %d %s", n, b)
	}
	now, _ := json.Marshal(map[string]any{"text": strings.Replace(text, "scene.den_mood_1", "now", 1)})
	if n, b, _ := ask(key, "POST", "/api/panels/uses", string(now)); n != 200 || !strings.Contains(b, "cover.den_blind_1") {
		t.Errorf("what the button of the hour uses: %d %s", n, b)
	}
	if n, _, _ := ask(key, "POST", "/api/panels/before", id+"}"); n != 422 {
		t.Errorf("there is nothing before the first: %d", n)
	}
	two, _ := json.Marshal(map[string]any{"id": is.Panel.ID, "name": "Den", "text": strings.Replace(text, "mood_1", "mood_2", 1)})
	if n, b, _ := ask(key, "POST", "/api/panels/save", string(two)); n != 200 {
		t.Errorf("changing it: %d %s", n, b)
	}
	if n, b, _ := ask(key, "POST", "/api/panels/before", id+"}"); n != 200 || !strings.Contains(b, "scene.den_mood_1") {
		t.Errorf("what was before: %d %s", n, b)
	}
	bad, _ := json.Marshal(map[string]any{"name": "Bad", "text": strings.Replace(text, "kind: key", "kind: nothing", 1)})
	if n, b, _ := ask(key, "POST", "/api/panels/save", string(bad)); n != 422 || !strings.Contains(b, `"error"`) || !strings.Contains(b, `"part":1`) {
		t.Errorf("a wrong one: %d %s", n, b)
	}
	if n, b, _ := ask(key, "POST", "/api/apply", "{"); n != 400 || !strings.Contains(b, `"error"`) {
		t.Errorf("nonsense: %d %s", n, b)
	}
}
