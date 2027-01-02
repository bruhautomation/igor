package panel

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/bruhautomation/igor/internal/face"
	"github.com/bruhautomation/igor/internal/settings"
)

func aFace(name, says string) string {
	return fmt.Sprintf(`{"igor":1,"name":%q,"use":["home","screensaver"],"parts":[{"kind":"text","at":[0,0,900,300],"size":60,"text":%q}]}`, name, says)
}

func (f *flat) lib() (out struct {
	Mine    []sight
	Gallery []exhibit
	Away    string
}) {
	f.t.Helper()
	if err := json.Unmarshal([]byte(f.good("GET", "/api/library", "")), &out); err != nil {
		f.t.Fatal(err)
	}
	return out
}

func (f *flat) has(i int, id, says string) {
	f.t.Helper()
	k, ok := f.owns[i].Pack(id)
	if !ok || !strings.Contains(string(k.Doc), says) {
		f.t.Errorf("%s has %s as %.200s, not with %q", string(rune('a'+i)), id, k.Doc, says)
	}
}

// What is used from the gallery stays as it is. Who changes it gets a copy, which takes its place; who changes their own
// changes it in place, on every device that has it. What was before can come back.
func TestLibrary(t *testing.T) {
	f := newFlat(t, "Den", "Hall")
	use := func(id string, more string) {
		t.Helper()
		var is struct {
			ID  string
			Set map[string]any
			Bad map[string]string
		}
		if err := json.Unmarshal([]byte(f.good("POST", "/api/library/use", `{"kind":"face","id":"`+id+`","devices":["a","b"]`+more+`}`)), &is); err != nil || len(is.Bad) > 0 {
			t.Fatal(err, is.Bad)
		}
		for i, s := range f.sets {
			s.OfferOwn(func(use string) []settings.Option { return f.owns[i].Offers(use) })
			for k, v := range is.Set {
				if err := s.Set(k, v); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	use("rings", "")
	if l := f.lib().Mine; len(l) != 1 || !l[0].Pristine || len(l[0].On) != 2 {
		t.Fatalf("the library has %+v", l)
	}

	// An assistant changes the one in use on one device.
	f.good("POST", "/api/looks/a", `{"kind":"face","id":"own-rings","doc":`+aFace("Rings", "first")+`}`, `"id":"own-rings-2"`, `"copied":true`, `"name":"My Rings"`)
	if is := f.sets[0].Str("home.style"); is != "own-rings-2" {
		t.Errorf("the device still shows %s", is)
	}
	if is := f.sets[1].Str("home.style"); is != "own-rings" {
		t.Errorf("the other device shows %s, and nobody asked for that", is)
	}
	if b := f.good("GET", "/api/library/own-rings", ""); strings.Contains(b, "first") {
		t.Error("the one of the gallery was changed")
	}

	// Their own is changed in place, everywhere, also where it was away.
	use("own-rings-2", "")
	f.away[1] = true
	f.good("POST", "/api/library/save", `{"id":"own-rings-2","doc":`+aFace("My Rings", "second")+`}`, `"id":"own-rings-2"`, `"Hall: `)
	f.has(0, "own-rings-2", "second")
	f.has(1, "own-rings-2", "first")
	f.away[1] = false
	f.lib()
	f.has(1, "own-rings-2", "second")

	// What was before comes back, and is one more version.
	var old string
	for _, o := range f.lib().Mine {
		if o.ID == "own-rings-2" {
			if len(o.Versions) != 2 || o.From != "rings" {
				t.Fatalf("it has %+v", o)
			}
			old = o.Versions[1].V
		}
	}
	f.good("POST", "/api/library/save", `{"id":"own-rings-2","back":"`+old+`"}`)
	f.has(0, "own-rings-2", "first")
	f.has(1, "own-rings-2", "first")

	// A name is changed without the rest, and a copy is another one.
	f.good("POST", "/api/library/save", `{"id":"own-rings-2","name":"Circles"}`, `"name":"Circles"`)
	f.has(0, "own-rings-2", "Circles")
	f.good("POST", "/api/library/copy", `{"kind":"face","id":"own-rings-2"}`, `"id":"own-my-circles"`)
	f.good("POST", "/api/library/copy", `{"kind":"theme","id":"moss","name":"Woods"}`, `"id":"own-woods"`)

	// It goes only when nothing shows it, and stays away.
	if n, b := f.ask_("POST", "/api/library/save", `{"id":"own-rings-2","gone":true}`); n != http.StatusUnprocessableEntity || !strings.Contains(b, "uses it") {
		t.Errorf("it is in use, and went: %d %s", n, b)
	}
	for _, s := range f.sets {
		_ = s.Set("home.style", "clock")
	}
	f.away[1] = true // it still has it when it comes back
	f.good("POST", "/api/library/save", `{"id":"own-rings-2","gone":true}`)
	f.away[1] = false
	for _, o := range f.lib().Mine {
		if o.ID == "own-rings-2" {
			t.Error("what was deleted came back from a device that was away")
		}
	}
	if _, ok := f.owns[1].Pack("own-rings-2"); ok {
		t.Error("the device that was away keeps it")
	}

	// To share one, it comes as a folder of the gallery.
	b := f.good("GET", "/api/library/own-woods/folder.zip", "")
	z, err := zip.NewReader(bytes.NewReader([]byte(b)), int64(len(b)))
	if err != nil || len(z.File) != 2 || z.File[0].Name != "woods/about.json" || z.File[1].Name != "woods/theme.json" {
		t.Errorf("the folder is %v %v", z, err)
	}
}

// What somebody put on a device without this app is taken in, and changes nothing elsewhere.
func TestAdopted(t *testing.T) {
	f := newFlat(t, "Den", "Hall")
	for i, says := range []string{"here", "there"} {
		if err := f.owns[i].Put(face.Pack{ID: "own-words", Kind: "face", Doc: []byte(aFace("Words", says))}); err != nil {
			t.Fatal(err)
		}
	}
	l := f.lib().Mine
	if len(l) != 1 || len(l[0].Versions) != 2 || l[0].Pristine {
		t.Fatalf("the library has %+v", l)
	}
	f.has(0, "own-words", "here")
	f.has(1, "own-words", "there")

	// It is there after a new start too.
	p := &Panel{Dir: f.Dir, Find: f.Find}
	if err := p.Setup(); err != nil {
		t.Fatal(err)
	}
	if o, ok := p.library.get("own-words"); !ok || len(o.Versions) != 2 {
		t.Errorf("after a new start: %+v", o)
	}
}

// What was added on GitHub since this app was made can be used too, when its files are the ones the list says.
func TestGalleryNews(t *testing.T) {
	doc := aFace("Fresh", "new")
	sum := sha256.Sum256([]byte(doc))
	item := func(id, sum, set string) string {
		return fmt.Sprintf(`{"kind":"face","id":%q,"name":"Fresh","by":"Somebody","use":["home"],"files":{"face.json":{"sum":%q,"size":%d}}%s}`, id, sum, len(doc), set)
	}
	good, wrong := hex.EncodeToString(sum[:]), strings.Repeat("0", 64)
	list := `{"igor":1,"items":[` + strings.Join([]string{item("fresh", good, ""), item("false", wrong, ""), item("../out", good, ""), item("rings", wrong, ""), item("later", good, `,"set":{"home.style":"later"}`)}, ",") + `]}`
	var asked atomic.Int32
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch asked.Add(1); r.URL.Path {
		case "/index.json":
			_, _ = w.Write([]byte(list))
		case "/faces/fresh/face.json", "/faces/false/face.json":
			_, _ = w.Write([]byte(doc))
		default:
			http.NotFound(w, r)
		}
	}))
	defer hub.Close()
	f := newFlat(t, "Den")
	f.lib()
	if asked.Load() != 0 {
		t.Error("it asked GitHub, and was told not to")
	}
	f.Gallery = hub.URL
	got := map[string]bool{}
	for _, x := range f.lib().Gallery {
		if x.New {
			got[x.ID] = true
		}
	}
	if len(got) != 2 || !got["fresh"] || !got["false"] {
		t.Errorf("new are %v", got)
	}
	f.lib()
	if n := asked.Load(); n != 1 {
		t.Errorf("it asked %d times on one day", n)
	}
	f.good("POST", "/api/library/use", `{"kind":"face","id":"fresh","devices":["a"]}`, `"home.style":"own-fresh"`)
	f.has(0, "own-fresh", "new")
	if n, b := f.ask_("POST", "/api/library/use", `{"kind":"face","id":"false","devices":["a"]}`); n == http.StatusOK {
		t.Errorf("a file that is not the one in the list was taken: %s", b)
	}
	// Without GitHub there is still what was there.
	hub.Close()
	f.exhibition.at = f.exhibition.at.AddDate(0, 0, -2)
	if l := f.lib(); l.Away == "" || len(l.Gallery) < 30 {
		t.Errorf("without GitHub: %q, %d things", l.Away, len(l.Gallery))
	}
	if _, err := f.exhibited(context.Background(), "face", "fresh", "face.json"); err != nil {
		t.Errorf("what was fetched before is not kept: %v", err)
	}
}

// Everything that comes with Igor and can be chosen is in the gallery, so that it can be seen there.
func TestComesWithIgor(t *testing.T) {
	in := map[string]bool{}
	for _, x := range bundled() {
		if x.Shot == "" {
			t.Errorf("%s has no picture", x.ID)
		}
		for k, v := range x.Set {
			in[fmt.Sprint(k, "=", v)] = true
			if s := settings.Memory(nil); s.Set(k, v) != nil {
				t.Errorf("%s: %s cannot be %v", x.ID, k, v)
			}
		}
	}
	for _, d := range settings.List {
		switch d.Key {
		case "home.style", "saver.kind", "sound.theme", "look.ground", "clock.face":
			for _, o := range d.Options {
				if o.Value != "dark" || d.Key == "look.ground" { // a screen that is off needs no picture
					if !in[d.Key+"="+o.Value] {
						t.Errorf("the gallery has nothing for %s %s", d.Name, o.Name)
					}
				}
			}
		}
	}
}
