package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bruhautomation/igor/internal/face"
)

// packs are all faces and themes of the gallery.
func packs(t *testing.T) (out []face.Pack) {
	for _, k := range [][2]string{{"face", "faces"}, {"theme", "themes"}} {
		all, _ := filepath.Glob("../../gallery/" + k[1] + "/*/" + k[0] + ".json")
		for _, at := range all {
			doc, err := os.ReadFile(at)
			if err != nil {
				t.Fatal(err)
			}
			p := face.Pack{Kind: k[0], ID: "own-" + filepath.Base(filepath.Dir(at)), Doc: doc, Files: map[string][]byte{}}
			if k[0] == "face" {
				for _, n := range face.Named(doc) {
					p.Files[n], _ = os.ReadFile(filepath.Join(filepath.Dir(at), n))
				}
			}
			out = append(out, p)
		}
	}
	if len(out) < 5 {
		t.Fatal("where is the gallery?")
	}
	return out
}

func TestGallery(t *testing.T) {
	for _, p := range packs(t) {
		t.Run(p.ID, func(t *testing.T) {
			t.Parallel()
			for _, z := range [][2]int{{960, 480}, {600, 1024}} {
				for _, show := range []string{"", "night"} {
					if _, err := Portrait(p, show, "23:59", z[0], z[1]); err != nil {
						t.Errorf("%s at %v: %v", show, z, err)
					}
				}
			}
		})
	}
}

const small = `{"igor":1,"name":"Small","use":["home","screensaver"],"background":{"color":"#102030"},"parts":[
 {"kind":"text","at":[100,100,600,200],"text":"{time}","size":150,"color":"#ff0000"},
 {"kind":"box","at":[900,500,200,100],"color":"#00ff00","when":"timer"},
 {"kind":"icon","at":[100,400,100,100],"icon":"{sky}","opens":"weather"}]}`

func TestOwnFace(t *testing.T) {
	b := newBench(t, 1280, 800)
	b.Own = face.Open("")
	b.Set.OfferOwn(b.Own.Offers)
	if err := b.Own.Put(face.Pack{Kind: "face", ID: "own-small", Doc: json.RawMessage(small)}); err != nil {
		t.Fatal(err)
	}
	if err := b.Set.Set("home.style", "own-small"); err != nil {
		t.Fatal(err)
	}
	b.run(6 * time.Second)
	at := func(x, y int) [3]uint8 { c := b.glass.RGBAAt(x, y); return [3]uint8{c.R, c.G, c.B} }
	if at(1000, 300) != [3]uint8{16, 32, 48} {
		t.Fatal("its background is not there:", at(1000, 300))
	}
	if at(1000, 550) != [3]uint8{16, 32, 48} {
		t.Error("what waits for a timer is there without one")
	}
	b.Timers = []Timer{{Name: "Tea", Total: time.Minute, Ends: b.at.Add(time.Minute)}}
	b.run(time.Second)
	if at(1000, 550) != [3]uint8{0, 255, 0} {
		t.Error("what waits for a timer does not come:", at(1000, 550))
	}
	// One that fails is given up, and Igor's own home screen is back.
	b.Own.Spoil("own-small")
	b.run(time.Second)
	if at(1000, 300) == [3]uint8{16, 32, 48} {
		t.Error("a face that fails is still there")
	}
	// As does one that was taken away while it was in use.
	_ = b.Own.Drop("own-small")
	b.run(time.Second)
	if at(1000, 300) == [3]uint8{16, 32, 48} {
		t.Error("a face that was taken away is still there")
	}
}

func TestOwnSaver(t *testing.T) {
	b := newBench(t, 800, 1280)
	b.Own = face.Open("")
	b.Set.OfferOwn(b.Own.Offers)
	doc := strings.Replace(small, `"background"`, `"tall":[{"kind":"box","at":[0,1000,800,280],"color":"#ffffff"}],"background"`, 1)
	if err := b.Own.Put(face.Pack{Kind: "face", ID: "own-small", Doc: json.RawMessage(doc)}); err != nil {
		t.Fatal(err)
	}
	if err := b.Set.Set("saver.kind", "own-small"); err != nil {
		t.Fatal(err)
	}
	b.run(6 * time.Second)
	b.Shell.sleep(true)
	b.run(4 * time.Second)
	for range 3 { // whatever way it stands aside, what reaches the edge does so
		for _, x := range []int{0, 799} {
			if c := b.glass.RGBAAt(x, 1279); c.R != 255 {
				t.Errorf("there is a gap at the edge %d: %v", x, c)
			}
		}
		b.run(61 * time.Second)
	}
}
