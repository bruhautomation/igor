package voice

import (
	"context"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	esphome "github.com/ygelfand/go-esphome-device"

	"github.com/bruhautomation/igor/internal/audio"
	"github.com/bruhautomation/igor/internal/settings"
)

// tape is a microphone that hears a recording, as fast as it is read.
type tape struct {
	s    []int16
	at   time.Time
	over func()
}

func (m *tape) Read(b []int16) (time.Time, error) {
	if len(m.s) < len(b) {
		m.over()
		return m.at, io.EOF
	}
	m.s = m.s[copy(b, m.s):]
	m.at = m.at.Add(20 * time.Millisecond)
	return m.at, nil
}
func (m *tape) Close() error { return nil }

// hangs says whether a recording ends a call, heard by all that listens on a device.
func hangs(t *testing.T, file string, is, talks bool) (ended bool) {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	const quiet = 4 * 16000
	s := make([]int16, quiet+len(b)/2+16000)
	for i := 0; i+1 < len(b); i += 2 {
		s[quiet+i/2] = int16(binary.LittleEndian.Uint16(b[i:]))
	}
	for i := range s {
		s[i] += int16(i*7919%121 - 60) // a room is never silent
	}
	e := &Engine{Set: settings.Memory(nil), Tell: func(State) {}, Mix: audio.New(still{}), Sat: &esphome.VoiceSatellite{},
		Alarm: func() bool { return false }, Taken: func() bool { return true },
		Ends: func() (bool, bool) { return is, talks }, Hang: func() { ended = true }}
	e.Setup("../../base/models")
	ctx, over := context.WithCancel(context.Background())
	e.Run(ctx, &tape{s: s, at: time.Now(), over: over})
	return ended
}

// "Stop" ends a call when nothing is said after it, with the wake word before it or without.
func TestHang(t *testing.T) {
	for _, c := range []struct {
		file            string
		is, talks, ends bool
	}{
		{"stop", true, true, true},
		{"hey-igor-stop", true, true, true},
		{"stop-doing-that", true, true, false},
		{"stop", false, true, false}, // turned off, or no call
		{"stop", true, false, true},  // it rings
	} {
		if got := hangs(t, filepath.Join("testdata", c.file+".raw"), c.is, c.talks); got != c.ends {
			t.Errorf("%s with %v, %v: it ends is %v", c.file, c.is, c.talks, got)
		}
	}
}
