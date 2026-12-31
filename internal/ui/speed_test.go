package ui

import (
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/settings"
)

// BenchmarkTalking is how long one frame of each listening display takes. To know it of a device, build the
// test for its processor (go test -c) and run it there.
func BenchmarkTalking(b *testing.B) {
	for _, how := range []string{"edge", "wave", "orb", "bars"} {
		b.Run(how, func(b *testing.B) {
			set, err := settings.Open(b.TempDir(), func(string) bool { return true })
			if err != nil {
				b.Fatal(err)
			}
			_ = set.Set("voice.look", how)
			p := NewPreview(set, "talk", 720, 1280, time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC), nil, nil, nil)
			next := func() {
				p.at = p.at.Add(33 * time.Millisecond)
				p.s.touched = p.at
				p.s.frame(p.at)
			}
			for range 60 {
				next()
			}
			for b.Loop() {
				next()
			}
		})
	}
}
