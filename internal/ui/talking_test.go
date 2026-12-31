package ui

import (
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/settings"
	"github.com/bruhautomation/openigor/internal/voice"
)

// Each listening display flares up, waits, moves with the voice, and shows that it thinks: four things that look
// different, whichever was chosen.
func TestStages(t *testing.T) {
	at := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	for _, how := range []string{"edge", "wave", "orb", "bars"} {
		set, err := settings.Open(t.TempDir(), func(string) bool { return true })
		if err != nil {
			t.Fatal(err)
		}
		_ = set.Set("voice.look", how)
		p := NewPreview(set, "talk", 1280, 800, at, nil, nil, nil)
		p.s.Do.Level = func() float64 { return 0 }
		run := func(d time.Duration, level float64) *image.RGBA {
			p.s.Do.Level = func() float64 { return level * spoken(p.at.Sub(at).Seconds()+.1) }
			var now *image.RGBA
			for end := p.at.Add(d); p.at.Before(end); {
				p.at = p.at.Add(33 * time.Millisecond)
				p.s.touched = p.at
				now, _, _ = p.s.frame(p.at)
			}
			m := image.NewRGBA(now.Rect)
			copy(m.Pix, now.Pix)
			return m
		}
		light := func(m *image.RGBA) (sum float64) {
			for i := 0; i < len(m.Pix); i += 4 {
				sum += float64(m.Pix[i]) + float64(m.Pix[i+1]) + float64(m.Pix[i+2])
			}
			return sum / float64(len(m.Pix))
		}
		shoot := func(name string, m *image.RGBA) float64 {
			if dir := os.Getenv("LOOK"); dir != "" {
				if f, err := os.Create(filepath.Join(dir, "stage-"+how+"-"+name+".png")); err == nil {
					_ = png.Encode(f, m)
					f.Close()
				}
			}
			return light(m)
		}
		began := shoot("1-begins", run(300*time.Millisecond, 0))
		still := run(2500*time.Millisecond, 0)
		waits := shoot("2-waits", still)
		apart := func(m *image.RGBA) (sum float64) {
			for i, v := range m.Pix {
				sum += math.Abs(float64(v) - float64(still.Pix[i]))
			}
			return sum / float64(len(m.Pix))
		}
		calm := apart(run(400*time.Millisecond, 0))
		hears := 0.
		var loudest *image.RGBA
		for range 30 {
			if m := run(66*time.Millisecond, 1); light(m) > hears {
				hears, loudest = light(m), m
			}
		}
		shoot("3-hears", loudest)
		p.s.Voice = voice.State{Phase: voice.Thinking, Heard: "Turn on the lights in the kitchen"}
		thinks := shoot("4-thinks", run(900*time.Millisecond, 0))
		t.Logf("%s: begins %.2f, waits %.2f, hears %.2f, thinks %.2f", how, began, waits, hears, thinks)
		if d := apart(loudest); d < calm*1.4 {
			t.Errorf("%s hardly moves with the voice: %.2f, and %.2f without one", how, d, calm)
		}
	}
}
