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

// flat is a Hub with some devices, and what another app asks of it.
type flat struct {
	*Panel
	t    *testing.T
	sets []*settings.Store
	owns []*owner
	away []bool
}

func newFlat(t *testing.T, names ...string) *flat {
	t.Helper()
	f := &flat{t: t, away: make([]bool, len(names))}
	var all []Found
	for i, n := range names {
		set, err := settings.Open(t.TempDir(), func(string) bool { return true })
		if err != nil {
			t.Fatal(err)
		}
		o := &owner{Shelf: face.Open(t.TempDir())}
		offer := func() { set.OfferOwn(func(use string) []settings.Option { return o.Offers(use) }) }
		s := &web.Server{Set: set, Name: func() string { return n }, Up: func() bool { return true }, House: func() string { return "" }, Own: o, Sounds: &player{Library: audio.Shelf(t.TempDir())}}
		if err := s.Setup(t.TempDir()); err != nil {
			t.Fatal(err)
		}
		dev := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if f.away[i] {
				http.Error(w, "away", http.StatusBadGateway)
				return
			}
			offer()
			s.Handler().ServeHTTP(w, r)
		}))
		t.Cleanup(dev.Close)
		f.sets, f.owns = append(f.sets, set), append(f.owns, o)
		all = append(all, Found{ID: string(rune('a' + i)), Name: n, Address: strings.TrimPrefix(dev.URL, "http://"), Code: s.Code()})
	}
	f.Panel = &Panel{Dir: t.TempDir(), Find: func(context.Context) ([]Found, error) { return all, nil }}
	if err := f.Setup(); err != nil {
		t.Fatal(err)
	}
	f.kept.Brain = "k"
	f.good("GET", "/api/devices", "")
	return f
}

func (f *flat) ask_(method, path, body string) (int, string) {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer k")
	w := httptest.NewRecorder()
	f.Brain().ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

func (f *flat) good(method, path, body string, has ...string) string {
	f.t.Helper()
	n, b := f.ask_(method, path, body)
	if n != http.StatusOK {
		f.t.Fatalf("%s %s: %d %s", method, path, n, b)
	}
	for _, x := range has {
		if !strings.Contains(b, x) {
			f.t.Errorf("%s %s has no %s: %.300s", method, path, x, b)
		}
	}
	return b
}

// Another app can look at the gallery, bring a face with its font to a device, change a part of it, see it, and take it away.
func TestLooks(t *testing.T) {
	f := newFlat(t, "Den")
	p, o, good, ask := f.Panel, f.owns[0], f.good, f.ask_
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
	// What is as the gallery has it stays so: the change is in a copy, which takes its place.
	good("POST", "/api/looks/a", `{"kind":"face","id":"own-poster","like":"own-poster","doc":`+string(doc)+`}`, `"name":"Mine"`, `"id":"own-poster-2"`, `"copied":true`)
	good("POST", "/api/looks/a", `{"kind":"face","id":"own-poster-2","like":"own-poster-2","doc":`+string(doc)+`}`, `"id":"own-poster-2"`)
	good("POST", "/api/looks/a/picture", `{"kind":"face","id":"own-x","like":"own-poster","show":"night","doc":`+string(doc)+`}`, "PNG")
	if o.drew.Show != "night" || len(o.drew.Files) != 1 {
		t.Errorf("it drew %s with %d files", o.drew.Show, len(o.drew.Files))
	}
	good("GET", "/api/looks/a", "", `"name":"Mine"`)
	good("POST", "/api/looks/a", `{"kind":"theme","id":"own-moss","like":"moss"}`, `"colors":true`)
	good("POST", "/api/looks/a", `{"kind":"theme","id":"own-ring","doc":{"igor":1,"name":"Ring","settings":{"lights.color":"blue"}}}`, `"colors":false`, `"lights.color":"blue"`)
	good("POST", "/api/looks/a", `{"id":"own-poster","gone":true}`)
	good("POST", "/api/looks/a", `{"id":"own-poster-2","gone":true}`)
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
	r := httptest.NewRequest("GET", "/api/looks/a", nil)
	w := httptest.NewRecorder()
	if p.Handler().ServeHTTP(w, r); w.Code == http.StatusOK {
		t.Error("the page answers it too")
	}
}
