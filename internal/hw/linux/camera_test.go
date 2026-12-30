package linux

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

var lens = Camera{Sensor: "eye", Chain: []string{".in", ".out"}, Size: [2]int{640, 480}, First: "bggr", Lines: 3000, Gain: 128, Most: 15, Black: 64}

// room is a raw picture: gray that gets lighter to the right, under a warm lamp, with a red patch.
func room(c Camera, light float64) []byte {
	raw := make([]byte, c.row()*c.Size[1])
	for y := range c.Size[1] {
		line := raw[y*c.row():]
		for x := range c.Size[0] {
			rgb := [3]float64{1.4, 1, .6}
			v := (.15 + .85*float64(x)/float64(c.Size[0])) * light
			if x > 280 && x < 360 && y > 200 && y < 280 {
				rgb = [3]float64{1.4, .15, .1}
			}
			i := 1
			if y%2 == x%2 {
				i = 0
				if (y%2 == 0) == (c.First == "bggr") {
					i = 2
				}
			}
			n := uint16(min(float64(c.Black)+v*rgb[i], 1023))
			at, bit := x/4*5+x%4*10/8, x%4*2
			line[at] |= uint8(n << bit)
			line[at+1] |= uint8(n >> (8 - bit))
		}
	}
	return raw
}

func TestDevelop(t *testing.T) {
	for _, first := range []string{"bggr", "rggb"} {
		c := lens
		c.First = first
		m := c.develop(room(c, 600))
		if m.Rect.Dx() != 320 || m.Rect.Dy() != 240 {
			t.Fatal(m.Rect)
		}
		left, right, patch := m.RGBAAt(20, 120), m.RGBAAt(280, 120), m.RGBAAt(160, 120)
		if left.G >= right.G || right.G < 180 {
			t.Errorf("%s: dark %v, light %v", first, left, right)
		}
		if d := math.Abs(float64(right.R) - float64(right.B)); d > 25 {
			t.Errorf("%s: gray came out as %v", first, right)
		}
		if int(patch.R) < int(patch.G)+60 || int(patch.R) < int(patch.B)+60 {
			t.Errorf("%s: red came out as %v", first, patch)
		}
	}
}

// Whatever the room's light, the exposure finds it, or ends at what the sensor can do.
func TestExposure(t *testing.T) {
	for _, light := range []float64{.0005, .02, .3, 40} {
		lines, gain := 0, 0.
		e := exposer{Camera: lens, set: func(l int, g float64) { lines, gain = l, g }}
		e.begin()
		n := 0
		for ; n < 60 && !e.look(room(lens, float64(lines)*gain*light)); n++ {
		}
		if n == 60 || lines < short || lines > lens.Lines || gain < 1 || gain > lens.Most {
			t.Errorf("light %v: %d lines, gain %v after %d pictures", light, lines, gain, n)
		}
		if is := e.meter(room(lens, float64(lines)*gain*light)); light == .02 || light == .3 {
			if is < aim*.85 || is > aim*1.15 {
				t.Errorf("light %v ends at %v", light, is)
			}
		}
	}
}

func TestCameraFiles(t *testing.T) {
	was := videos
	defer func() { videos = was }()
	videos = t.TempDir()
	for n, name := range map[string]string{"v4l-subdev0": "1a.out", "v4l-subdev1": "eye 2-0036", "v4l-subdev2": "1a.in", "video3": "1a.out video stream"} {
		_ = os.MkdirAll(filepath.Join(videos, n), 0o755)
		_ = os.WriteFile(filepath.Join(videos, n, "name"), []byte(name+"\n"), 0o644)
	}
	got := lens.Files()
	if len(got) != 4 || got[0] != "/dev/v4l-subdev1" || got[1] != "/dev/v4l-subdev2" || got[2] != "/dev/v4l-subdev0" || got[3] != "/dev/video3" {
		t.Error(got)
	}
	_ = os.RemoveAll(filepath.Join(videos, "v4l-subdev1"))
	if got := lens.Files(); got != nil {
		t.Error("a missing sensor was not noticed:", got)
	}
	if _, err := OpenCamera(lens).Picture(t.Context()); err == nil {
		t.Error("a picture without a sensor")
	}
}
