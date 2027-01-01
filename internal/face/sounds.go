package face

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Sounds is a set of sounds: which file is for what. A device keeps each as a sound of the owner's own.
type Sounds struct {
	Igor   int               `json:"igor"`
	Name   string            `json:"name"`
	Sounds map[string]string `json:"sounds"`
}

// Moments are when a device makes a sound: its settings are these after "sound.".
var Moments = []string{"tap", "let", "swipe", "step", "heard", "done", "sorry", "timer", "announce", "call", "open", "close", "mute", "unmute", "note", "battery", "lost", "back", "start"}

// ReadSounds checks a set and its files: plain WAV with one channel of 16 bits at 48000, up to 30 seconds.
func ReadSounds(doc []byte, file func(name string) ([]byte, error)) error {
	var s Sounds
	if err := strict(doc, &s); err != nil {
		return err
	}
	if err := begins(s.Igor, s.Name); err != nil {
		return err
	}
	if len(s.Sounds) == 0 {
		return errors.New(`there are no "sounds"`)
	}
	sum := 0
	for _, when := range slices.Sorted(maps.Keys(s.Sounds)) {
		name := s.Sounds[when]
		if !slices.Contains(Moments, when) {
			return fmt.Errorf("there is no sound for %q. There are %s", when, strings.Join(Moments, ", "))
		}
		if !filed.MatchString(name) || !strings.HasSuffix(name, ".wav") {
			return fmt.Errorf("%q has to be a .wav file that lies beside sounds.json", name)
		}
		b, err := file(name)
		if err != nil {
			return fmt.Errorf("the file %q is not there", name)
		}
		sum += len(b)
		le := binary.LittleEndian
		if len(b) < 1000 || string(b[:4]) != "RIFF" || string(b[8:16]) != "WAVEfmt " || le.Uint32(b[16:]) != 16 || le.Uint16(b[20:]) != 1 || le.Uint16(b[22:]) != 1 || le.Uint32(b[24:]) != 48000 || le.Uint16(b[34:]) != 16 || string(b[36:40]) != "data" {
			return fmt.Errorf("%q has to be a plain WAV: one channel, 16 bits, 48000 a second", name)
		}
		if len(b) > 44+30*96000 {
			return fmt.Errorf("%q is longer than 30 seconds", name)
		}
	}
	if sum > MostBytes {
		return fmt.Errorf("its files are %.1f MB: there can be %d", float64(sum)/(1<<20), MostBytes>>20)
	}
	return nil
}

// Named are the files that a face names.
func Named(doc []byte) (out []string) {
	var f Face
	_ = json.Unmarshal(doc, &f)
	for _, n := range f.Fonts {
		out = append(out, n)
	}
	out = append(out, f.Background.Image)
	for _, p := range slices.Concat(f.Parts, f.Tall) {
		out = append(out, p.Image)
	}
	slices.Sort(out)
	return slices.DeleteFunc(slices.Compact(out), func(n string) bool { return n == "" })
}
