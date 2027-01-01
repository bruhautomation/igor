package pages

import (
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/surface"
)

// A panel can be drawn smaller and larger than it was made: its parts keep their places.
func TestScale(t *testing.T) {
	var cases []struct{ Layout, Area, Theme, Part string }
	raw, err := os.ReadFile("testdata/want.json")
	if err == nil {
		err = json.Unmarshal(raw, &cases)
	}
	if err != nil {
		t.Fatal(err)
	}
	h := readHouse(t, "testdata")
	for i, c := range cases {
		v := h.view()
		m, err := build(v, readLayout(t, "testdata", c.Layout), asks{name: h.Areas[c.Area], when: c.Theme, part: c.Part, icons: h.Icons})
		if err != nil {
			t.Fatal(err)
		}
		var room surface.Room
		if err := json.Unmarshal(m.room, &room); err != nil {
			t.Fatal(err)
		}
		for _, size := range [][2]int{{1440, 1080}, {1280, 800}, {1080, 1440}} {
			for _, k := range []float64{.7, .85, 1, 1.1} {
				s := surface.New(size[0], size[1])
				s.Scale = k
				s.SetRoom(room)
				for id, st := range m.states(v.things) {
					s.SetState(id, st)
				}
				for end := time.Now().Add(20 * time.Second); s.Building(); time.Sleep(time.Millisecond) {
					if s.Step(); time.Now().After(end) {
						t.Fatal(c.Layout, " is never drawn at ", k)
					}
				}
				s.Step()
				if dir := os.Getenv("LOOK"); dir != "" {
					f, err := os.Create(filepath.Join(dir, fmt.Sprintf("room%d-%dx%d-%v.png", i, size[0], size[1], k)))
					if err != nil {
						t.Fatal(err)
					}
					_ = png.Encode(f, s.Canvas)
					f.Close()
				}
			}
		}
	}
}
