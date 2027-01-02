package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/bruhautomation/igor/internal/audio"
	"github.com/bruhautomation/igor/internal/face"
	"github.com/bruhautomation/igor/internal/paint"
	"github.com/bruhautomation/igor/internal/settings"
)

// What a sound is for, in words.
var moments = map[string]string{"tap": "Press", "let": "Let go", "swipe": "Swipe", "step": "Volume", "heard": "It listens", "done": "It has heard you", "sorry": "Something is wrong",
	"timer": "Timer", "announce": "Announcement", "call": "Intercom", "open": "Call begins", "close": "Call ends", "mute": "Microphone off", "unmute": "Microphone on", "note": "Message",
	"battery": "Battery low", "lost": "Connection lost", "back": "Connection back", "start": "Start"}

// waves draws a set of sounds: each with what it is for, and its wave, all on the same scale of time.
func waves(dir string, doc []byte, w, h int) ([]byte, error) {
	var s face.Sounds
	if err := json.Unmarshal(doc, &s); err != nil {
		return nil, err
	}
	all := map[string][]byte{}
	for n, file := range s.Sounds {
		b, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			return nil, err
		}
		all[n] = b[44:]
	}
	return wave(s.Name, all, w, h)
}

// themeWaves does the same for a set that comes with Igor.
func themeWaves(name, theme string, w, h int) ([]byte, error) {
	l, all := audio.Shelf(""), map[string][]byte{}
	for _, when := range face.Moments {
		id := theme + "-" + settings.Part("sound."+when)
		s := l.Sound(id)
		switch when {
		case "tap":
			s = l.Press(id, 1)
		case "let":
			s = l.Release("same", theme+"-press")
		case "swipe":
			s = l.Press(id, 1)
		}
		var b []byte
		for i := 0; i+1 < len(s); i += 2 { // one of the two sides
			b = binary.LittleEndian.AppendUint16(b, uint16(s[i]))
		}
		if len(b) > 0 {
			all[when] = b
		}
	}
	return wave(name, all, w, h)
}

func wave(name string, all map[string][]byte, w, h int) ([]byte, error) {
	c := paint.On(image.NewRGBA(image.Rect(0, 0, w, h)))
	c.Fade(c.Rect, paint.Hex(0x14202b), paint.Hex(0x0a1016))
	u := float32(h) / 800
	c.Text(paint.Bold, 52*u, name, 60*u, 72*u, 0, paint.Hex(0xffffff))
	tones := []uint32{0x58b7ff, 0x5ee6b0, 0xffd166, 0xff8a6b, 0xc792ff}
	names := slices.Sorted(maps.Keys(all))
	longest := 1
	for _, b := range all {
		longest = max(longest, len(b)/2)
	}
	high := min((float32(h)-170*u)/float32(len(names)), 130*u)
	x0, x1 := 400*u, float32(w)-190*u
	for i, n := range names {
		y, b, col := 130*u+(float32(i)+.5)*high, all[n], paint.Hex(tones[i%len(tones)])
		c.Text(paint.Regular, min(30*u, high*.5), moments[n], 60*u, y, 0, paint.Hex(0xdfe8f0))
		count := len(b) / 2
		end := x0 + (x1-x0)*float32(count)/float32(longest)
		for x := x0; x < end; x += 5 * u {
			from, to := int((x-x0)/(x1-x0)*float32(longest)), int((x+5*u-x0)/(x1-x0)*float32(longest))
			top := 0
			for k := from; k < min(to, count); k++ {
				v := int(int16(binary.LittleEndian.Uint16(b[2*k:])))
				top = max(top, v, -v)
			}
			r := max(float32(top)/32768*high*.62, 1.5*u)
			c.Round(x, y-r, 3*u, 2*r, 1.5*u, col)
		}
		c.Text(paint.Regular, min(24*u, high*.4), fmt.Sprintf("%.1f s", float64(count)/48000), float32(w)-60*u, y, 1, paint.Hex(0x8fa3b3))
	}
	var b bytes.Buffer
	err := png.Encode(&b, c.RGBA)
	return b.Bytes(), err
}
