package audio

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/settings"
)

// The sounds that come with Igor. In keys, a file is some takes of one key: down, up, down, up, each as long
// as the others. In tones, a file is one sound. In themes is a directory for each theme: press is a key like
// those, notch and swipe are takes that only go one way, and the rest are sounds, called what settings.Part
// calls them. Where they all come from is in NOTICE.
//
//go:embed sounds
var shipped embed.FS

const (
	take = hw.Rate * 9 / 100 // samples of a take in a file of keys, or of notches
	pass = hw.Rate / 5       // and of swipes
)

// Longest is how long a sound of the owner's own may be, and Most how many of them a device keeps.
const (
	Longest = 30 * time.Second
	Most    = 40
)

// made are those that need no file.
var made = map[string][]int16{"hear": Heard, "got": Done, "sorry": Sorry, "ring": Ring, "call": Call, "hello": Hello}

// Library is every sound a device can make: those that come with Igor, and the owner's own.
type Library struct {
	dir  string
	mu   sync.Mutex
	own  map[string]string    // their names
	done map[string][]int16   // sounds, ready to play
	size int                  // samples in done
	keys map[string][][]int16 // takes, down and up by turns
	n    int
}

// Shelf opens the library. The owner's own sounds are kept in dir; without one there are none.
func Shelf(dir string) *Library {
	l := &Library{dir: dir, own: map[string]string{}, done: map[string][]int16{}, keys: map[string][][]int16{}}
	if dir != "" {
		if b, err := os.ReadFile(l.at("names.json")); err == nil {
			_ = json.Unmarshal(b, &l.own)
		}
		for id := range l.own {
			if _, err := os.Stat(l.at(id + ".wav")); err != nil || !settings.OwnSound(id) {
				delete(l.own, id)
			}
		}
	}
	return l
}

func (l *Library) at(name string) string { return filepath.Join(l.dir, name) }

// File is a sound as it was stored, and what kind of file that is; for one that is made here, the sound itself.
func (l *Library) File(id string) (b []byte, kind string) {
	if s := made[id]; s != nil {
		return Wav(s), "audio/wav"
	}
	if settings.OwnSound(id) {
		l.mu.Lock()
		_, is := l.own[id]
		l.mu.Unlock()
		if is {
			b, _ = os.ReadFile(l.at(id + ".wav"))
			return b, "audio/wav"
		}
		return nil, ""
	}
	if strings.ContainsAny(id, "/\\.") {
		return nil, ""
	}
	at := "sounds/tones/" + id
	if theme, part, is := settings.Themed(id); is {
		at = "sounds/themes/" + theme + "/" + part
	}
	for end, kind := range map[string]string{".flac": "audio/flac", ".mp3": "audio/mpeg"} {
		if b, err := shipped.ReadFile(at + end); err == nil {
			return b, kind
		}
	}
	return nil, ""
}

// Sound is a sound, ready to play; nil when there is none of that name.
func (l *Library) Sound(id string) []int16 {
	if s := made[id]; s != nil {
		return s
	}
	l.mu.Lock()
	s := l.done[id]
	l.mu.Unlock()
	if s != nil {
		return s
	}
	b, _ := l.File(id)
	if len(b) == 0 {
		return nil
	}
	s, err := all(b)
	if err != nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.size += len(s); l.size > 12<<20 { // 24 MB: somebody has tried a good many
		clear(l.done)
		l.size = len(s)
	}
	l.done[id] = s
	return s
}

// all reads a whole sound, without the silence some files begin with.
func all(b []byte) ([]int16, error) {
	src, err := Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer src.Close()
	var out []int16
	part, most := make([]int16, 32<<10), 2*int(Longest.Seconds()*hw.Rate)+hw.Rate
	for len(out) < most {
		n, err := src.Read(part)
		out = append(out, part[:n]...)
		if err == io.EOF {
			break
		} else if err != nil {
			return nil, err
		}
	}
	from := 0
	for from+1 < min(len(out), hw.Rate/2) && max(out[from], -out[from], out[from+1], -out[from+1]) < 60 {
		from += 2
	}
	if out = out[from:]; len(out) == 0 {
		return nil, errors.New("there is nothing in it")
	}
	return out, nil
}

// ways says whether that is the name of takes that only go one way.
func ways(name string) bool {
	_, part, is := settings.Themed(name)
	return is && (part == settings.Notch || part == settings.Swipe)
}

// takes are those of a key, of a notch or of a swipe.
func (l *Library) takes(name string) [][]int16 {
	l.mu.Lock()
	defer l.mu.Unlock()
	if t, was := l.keys[name]; was {
		return t
	}
	var out [][]int16
	at, long := "sounds/keys/"+name, take
	if theme, part, is := settings.Themed(name); is {
		switch part {
		case settings.Swipe:
			long = pass
			fallthrough
		case settings.Notch, settings.Press:
			at = "sounds/themes/" + theme + "/" + part
		default: // a sound, and no takes
			return nil
		}
	}
	if name == "mechanical-press" {
		at = "sounds/keys/clicky"
	}
	if b, err := shipped.ReadFile(at + ".flac"); err == nil {
		if src, err := Decode(bytes.NewReader(b)); err == nil {
			for {
				t := make([]int16, 2*long)
				n := 0
				for n < len(t) {
					k, err := src.Read(t[n:])
					if n += k; err != nil {
						break
					}
				}
				if n < len(t) {
					break
				}
				out = append(out, t)
			}
		}
	}
	l.keys[name] = out[:len(out)/2*2]
	return l.keys[name]
}

// key is one take of a key: always the same one for the same which, so that a button sounds like itself however often it
// is pressed. What comes up is what went down last.
func (l *Library) key(name string, up, which int, loud float64) []int16 {
	all := l.takes(name)
	if len(all) == 0 {
		return nil
	}
	l.mu.Lock()
	if up == 0 {
		l.n = which
	}
	at := l.n*2 + up
	if ways(name) {
		at = l.n
	}
	s := all[at%len(all)]
	l.mu.Unlock()
	return softer(s, loud)
}

func softer(s []int16, loud float64) []int16 {
	if s == nil {
		return nil
	}
	loud = min(max(loud, 0), 1)
	out := make([]int16, len(s))
	for i, v := range s {
		out[i] = int16(float64(v) * loud)
	}
	return out
}

// Press is a key going down, a notch or a swipe: which one of them, 0 to 1 loud, or a sound of the owner's own in its place.
func (l *Library) Press(name string, which int, loud float64) []int16 {
	if s := l.key(name, 0, which, loud); s != nil {
		return s
	}
	return softer(l.Sound(name), loud)
}

// Release is a key coming up: the one that went down, for "same". An own sound for a press has nothing that
// comes up.
func (l *Library) Release(name, down string) []int16 {
	if name == "same" {
		if name = down; settings.OwnSound(down) || ways(down) {
			return nil
		}
	}
	if s := l.key(name, 1, 0, 1); s != nil {
		return s
	}
	return l.Sound(name)
}

// slide is what a slider sounds like that a finger moves from one end to the other: slowly at first, then faster.
func (l *Library) slide(name string) []int16 {
	const n, long = 40, hw.Rate * 9 / 10
	out := make([]int16, 2*(long+take))
	for i := 1; i <= n; i++ {
		k := .5
		if i == n {
			k = 1
		}
		at := 2 * int(math.Acos(1-2*float64(i)/n)/math.Pi*long)
		for j, v := range l.key(name, 0, i, k) {
			if at+j < len(out) {
				out[at+j] = int16(min(max(int(out[at+j])+int(v), -32768), 32767))
			}
		}
	}
	return out
}

// Both is a key as somebody hears who tries it: down, and up a moment later. A notch is heard as all of
// those along a slider.
func (l *Library) Both(name string) []int16 {
	if _, part, _ := settings.Themed(name); ways(name) && part == settings.Notch {
		return l.slide(name)
	} else if ways(name) {
		return l.key(name, 0, 0, 1)
	}
	down, up := l.key(name, 0, 0, 1), l.key(name, 1, 0, 1)
	if down == nil {
		return l.Sound(name)
	}
	return append(append(down, make([]int16, 2*hw.Rate*4/100)...), up...)
}

// Taste is a theme as somebody hears who tries it: a press, some notches, the start and the end of listening,
// and a message.
func (l *Library) Taste(theme string) (out []int16) {
	at := 0 // samples
	put := func(s []int16, rest time.Duration) {
		if need := 2*at + len(s); need > len(out) {
			out = append(out, make([]int16, need-len(out))...)
		}
		for i, v := range s {
			out[2*at+i] = int16(min(max(int(out[2*at+i])+int(v), -32768), 32767))
		}
		at += int(rest * hw.Rate / time.Second)
	}
	put(l.Both(theme+"-press"), 420*time.Millisecond)
	put(l.Both(theme+"-press"), 520*time.Millisecond)
	put(l.Both(theme+"-notch"), 1050*time.Millisecond)
	put(l.Sound(theme+"-heard"), 950*time.Millisecond)
	put(l.Sound(theme+"-done"), 950*time.Millisecond)
	put(l.Sound(theme+"-note"), 0)
	return out
}

// Loop is a sound to repeat. One of the owner's own gets a rest at its end.
func (l *Library) Loop(id string) []int16 {
	s := l.Sound(id)
	if s != nil && settings.OwnSound(id) {
		s = append(s[:len(s):len(s)], make([]int16, 2*hw.Rate*6/10)...)
	}
	return s
}

// Own are the owner's own, by their names.
func (l *Library) Own() map[string]string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return maps.Clone(l.own)
}

// Learn takes in a sound of the owner's own, or gives one another name when there is nothing but the name.
func (l *Library) Learn(id, name string, wav []byte) error {
	if name = strings.TrimSpace(name); !settings.OwnSound(id) || name == "" || len(name) > 60 {
		return errors.New("a sound needs a name of up to 60 letters")
	}
	l.mu.Lock()
	_, is := l.own[id]
	n := len(l.own)
	l.mu.Unlock()
	if len(wav) > 0 {
		if !is && n >= Most {
			return fmt.Errorf("there are %d sounds already", Most)
		}
		if !bytes.HasPrefix(wav, []byte("RIFF")) {
			return errors.New("that is no WAV")
		}
		if _, err := all(wav); err != nil {
			return err
		}
		if err := os.MkdirAll(l.dir, 0o755); err != nil {
			return err
		}
		if err := settings.Write(l.at(id+".wav"), wav); err != nil {
			return err
		}
	} else if !is {
		return errors.New("there is no such sound")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.done, id)
	l.own[id] = name
	return l.keep()
}

// Forget lets go of one.
func (l *Library) Forget(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, is := l.own[id]; !is {
		return nil
	}
	delete(l.own, id)
	delete(l.done, id)
	_ = os.Remove(l.at(id + ".wav"))
	return l.keep()
}

// keep has l.mu.
func (l *Library) keep() error {
	b, _ := json.Marshal(l.own)
	return settings.Write(l.at("names.json"), b)
}

// Long is how long a sound takes.
func Long(s []int16) time.Duration { return time.Duration(len(s)/2) * time.Second / hw.Rate }

// Start is the beginning of a sound, ended softly.
func Start(s []int16, most time.Duration) []int16 {
	n := 2 * int(most*hw.Rate/time.Second)
	if len(s) <= n {
		return s
	}
	out, fade := slices.Clone(s[:n]), hw.Rate/2
	for i := range fade {
		out[n-1-i] = int16(int(out[n-1-i]) * i / fade)
	}
	return out
}

// Wav is a sound as a file.
func Wav(s []int16) []byte {
	b := make([]byte, 0, 44+2*len(s))
	four := func(n int) { b = append(b, byte(n), byte(n>>8), byte(n>>16), byte(n>>24)) }
	b = append(b, "RIFF"...)
	four(36 + 2*len(s))
	b = append(b, "WAVEfmt \x10\x00\x00\x00\x01\x00\x02\x00"...)
	four(hw.Rate)
	four(4 * hw.Rate)
	b = append(b, "\x04\x00\x10\x00data"...)
	four(2 * len(s))
	for _, v := range s {
		b = append(b, byte(v), byte(uint16(v)>>8))
	}
	return b
}
