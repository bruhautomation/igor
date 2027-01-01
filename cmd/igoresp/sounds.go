package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/bruhautomation/openigor/internal/audio"
	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/settings"
)

// moments are those the firmware has a sound for. It carries the themes, and no other sounds: there is no room for
// all of them, nor for the owner's own.
var moments = []string{"sound.start", "sound.step", "sound.heard", "sound.done", "sound.sorry", "sound.timer", "sound.call", "sound.open", "sound.close", "sound.mute", "sound.unmute"}

// begins is Igor's own sound for the start, which has no other choice here.
const begins = "igor"

// carried is a setting for a sound with only the choices that the firmware has.
func carried(d settings.Def) settings.Def {
	d.Options = slices.DeleteFunc(slices.Clone(d.Options), func(o settings.Option) bool {
		if d.Key == "sound.start" {
			return o.Value != begins && o.Value != "none"
		}
		_, _, is := settings.Themed(o.Value)
		return !is && o.Value != settings.AsTheme && o.Value != "none"
	})
	return d
}

const rate = 16000 // of the firmware's sounds, in one channel

// sounds packs the sounds of every theme: for each a byte for the length of its name, the name, how many samples it
// has in four bytes, where the coder begins in one, and four bits for each sample.
func sounds() ([]byte, error) {
	shelf := audio.Shelf("")
	var out []byte
	for _, name := range names() {
		s := shelf.Sound(name)
		if s == nil {
			return nil, fmt.Errorf("there is no sound %q", name)
		}
		pcm := slower(s)
		first, b := pack(pcm)
		out = append(append(out, byte(len(name))), name...)
		out = append(append(binary.LittleEndian.AppendUint32(out, uint32(len(pcm))), first), b...)
	}
	return out, nil
}

// names are the sounds the firmware carries.
func names() []string {
	out := []string{begins}
	for _, t := range settings.Themes {
		for _, key := range moments {
			if key != "sound.start" {
				out = append(out, t.Value+"-"+settings.Part(key))
			}
		}
	}
	return out
}

// slower makes one channel at the firmware's rate out of a sound, without what is too high for that.
func slower(s []int16) []int16 {
	const by, half = hw.Rate / rate, 72
	var f [2*half + 1]float64
	sum := 0.
	for i := range f {
		x := float64(i - half)
		w := .5 + .5*math.Cos(math.Pi*x/(half+1))
		if f[i] = w * .92 / by; x != 0 {
			f[i] = w * math.Sin(math.Pi*x*.92/by) / (math.Pi * x)
		}
		sum += f[i]
	}
	n := len(s) / 2
	out := make([]int16, n/by)
	for i := range out {
		v := 0.
		for j, c := range f {
			if k := i*by + j - half; k >= 0 && k < n {
				v += c * (float64(s[2*k]) + float64(s[2*k+1])) / 2
			}
		}
		out[i] = int16(math.Round(min(max(v/sum, -32767), 32767)))
	}
	return out
}

// The steps of IMA's four bits a sample: base/esp/components/igor/hear.h undoes this.
var steps = func() (s [89]int) {
	for i, v := range strings.Fields(`7 8 9 10 11 12 13 14 16 17 19 21 23 25 28 31 34 37 41 45 50 55 60 66 73 80 88 97 107 118 130 143 157 173 190 209
		230 253 279 307 337 371 408 449 494 544 598 658 724 796 876 963 1060 1166 1282 1411 1552 1707 1878 2066 2272 2499 2749 3024 3327 3660 4026
		4428 4871 5358 5894 6484 7132 7845 8630 9493 10442 11487 12635 13899 15289 16818 18500 20350 22385 24623 27086 29794 32767`) {
		_, _ = fmt.Sscan(v, &s[i])
	}
	return
}()

func pack(s []int16) (first byte, out []byte) {
	best := math.Inf(1)
	for at := 0; at < len(steps); at += 4 { // a click is over before the coder has found its step by itself
		if _, wrong := coded(s, at, min(len(s), rate/50)); wrong < best {
			best, first = wrong, byte(at)
		}
	}
	out, _ = coded(s, int(first), len(s))
	return
}

func coded(s []int16, at, n int) (out []byte, wrong float64) {
	out = make([]byte, (n+1)/2)
	is := 0
	for i, v := range s[:n] {
		step, d, code := steps[at], int(v)-is, 0
		if d < 0 {
			code, d = 8, -d
		}
		got := step >> 3
		for bit, part := 4, step; bit > 0; bit, part = bit>>1, part>>1 {
			if d >= part {
				code, d, got = code|bit, d-part, got+part
			}
		}
		if code&8 != 0 {
			got = -got
		}
		is = min(max(is+got, -32768), 32767)
		at = min(max(at+[]int{-1, -1, -1, -1, 2, 4, 6, 8}[code&7], 0), 88)
		out[i/2] |= byte(code) << (4 * (i % 2))
		wrong += float64(int(v)-is) * float64(int(v)-is)
	}
	return out, wrong
}
