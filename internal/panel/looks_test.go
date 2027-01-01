package panel

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bruhautomation/igor/internal/audio"
	"github.com/bruhautomation/igor/internal/face"
	"github.com/bruhautomation/igor/internal/settings"
	"github.com/bruhautomation/igor/internal/web"
)

// owner is a device as far as its faces and themes go.
type owner struct {
	*face.Shelf
	drew web.Picture
}

func (o *owner) Draw(q web.Picture) (*image.RGBA, error) {
	if o.drew = q; q.Show == "wrong" {
		return nil, errors.New("there is no such page")
	}
	return image.NewRGBA(image.Rect(0, 0, 8, 8)), nil
}

// Another app can look at the gallery, bring a face with its font to a device, change a part of it, see it, and take it away.
func TestLooks(t *testing.T) {
	set, err := settings.Open(t.TempDir(), func(string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	o := &owner{Shelf: face.Open(t.TempDir())}
	s := &web.Server{Set: set, Name: func() string { return "Den" }, Up: func() bool { return true }, House: func() string { return "" }, Own: o, Sounds: &player{Library: audio.Shelf(t.TempDir())}}
	if err := s.Setup(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	dev := httptest.NewServer(s.Handler())
	defer dev.Close()
	p := &Panel{Dir: t.TempDir(), Find: func(context.Context) ([]Found, error) {
		return []Found{{ID: "a", Name: "Den", Address: strings.TrimPrefix(dev.URL, "http://"), Code: s.Code()}}, nil
	}}
	if err := p.Setup(); err != nil {
		t.Fatal(err)
	}
	p.kept.Brain = "k"
	h := p.Brain()
	ask := func(method, path, body string) (int, string) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer k")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	good := func(method, path, body string, has ...string) string {
		t.Helper()
		n, b := ask(method, path, body)
		if n != http.StatusOK {
			t.Fatalf("%s %s: %d %s", method, path, n, b)
		}
		for _, x := range has {
			if !strings.Contains(b, x) {
				t.Errorf("%s %s has no %s: %.300s", method, path, x, b)
			}
		}
		return b
	}
	good("GET", "/api/devices", "")
	good("GET", "/api/guide/faces", "", "# Faces")
	good("GET", "/api/gallery", "", `"id":"poster"`, `"id":"moss"`, `"id":"glass-bells"`, `"id":"movie-night"`, `"screensaver"`)
	good("GET", "/api/gallery/panel/movie-night", "", `"text":"`)
	good("POST", "/api/looks/a", `{"kind":"face","id":"own-poster","like":"poster"}`, `"name":"Poster"`, `"home"`)
	var is struct {
		Doc   map[string]any
		Files []string
	}
	_ = json.Unmarshal([]byte(good("GET", "/api/looks/a/own-poster", "", `"files":["AbrilFatface-Regular.ttf"]`)), &is)
	is.Doc["name"] = "Mine"
	doc, _ := json.Marshal(is.Doc)
	// One that is changed keeps the font, and so does a copy.
	good("POST", "/api/looks/a", `{"kind":"face","id":"own-poster","like":"own-poster","doc":`+string(doc)+`}`, `"name":"Mine"`)
	good("POST", "/api/looks/a/picture", `{"kind":"face","id":"own-x","like":"own-poster","show":"night","doc":`+string(doc)+`}`, "PNG")
	if o.drew.Show != "night" || len(o.drew.Files) != 1 {
		t.Errorf("it drew %s with %d files", o.drew.Show, len(o.drew.Files))
	}
	good("GET", "/api/looks/a", "", `"name":"Mine"`)
	good("POST", "/api/looks/a", `{"kind":"theme","id":"own-moss","like":"moss"}`, `"colors":true`)
	good("POST", "/api/looks/a", `{"kind":"theme","id":"own-ring","doc":{"igor":1,"name":"Ring","settings":{"lights.color":"blue"}}}`, `"colors":false`, `"lights.color":"blue"`)
	good("POST", "/api/looks/a", `{"id":"own-poster","gone":true}`)
	if all := o.All(); len(all) != 1 || all["own-moss"].Kind != "theme" {
		t.Errorf("the device has %v", all)
	}
	good("POST", "/api/gallery/sounds/glass-bells", "{}", `"sound.heard":"own-`)
	good("GET", "/api/sounds", "", "Glass bells: heard")
	for path, body := range map[string]string{
		"/api/looks/a":         `{"kind":"face","id":"own-x","like":"../themes/moss"}`,
		"/api/looks/a/picture": `{"kind":"theme","id":"own-x","like":"moss","show":"wrong"}`,
	} {
		if n, b := ask("POST", path, body); n != http.StatusUnprocessableEntity || !strings.Contains(b, `"error"`) {
			t.Errorf("%s %s: %d %s", path, body, n, b)
		}
	}
	for _, body := range []string{`{"kind":"face","id":"rings","like":"rings"}`, `{"kind":"face","id":"own-x"}`, `{"kind":"face","id":"own-x","doc":{"igor":1,"name":"X","use":["home"],"parts":[{"kind":"no"}]}}`, `{"kind":"theme","id":"own-x","doc":{"igor":1,"name":"X","settings":{"camera.on":true}}}`} {
		if n, b := ask("POST", "/api/looks/a", body); n != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", body, n, b)
		}
	}
	// The page itself has none of this.
	r := httptest.NewRequest("GET", "/api/gallery", nil)
	w := httptest.NewRecorder()
	if p.Handler().ServeHTTP(w, r); w.Code == http.StatusOK {
		t.Error("the page answers it too")
	}
}
