package linux

import (
	"encoding/binary"
	"fmt"
	"math"
)

// Format is how a sound chip lays out one sample.
type Format string

// The formats that home devices use. Chips with 24 bits in 32 put them at one end or the other, and
// the kernel calls both S32.
const (
	S16      Format = "s16"
	S24in3   Format = "s24-packed"
	S32      Format = "s32"     // the sample in the upper bits
	S24low   Format = "s32-low" // 24 bits in the lower ones
	unknown         = 0
	maxInput        = 32
)

func (f Format) or(d Format) Format {
	if f == "" {
		return d
	}
	return f
}

// bytes is the size of one sample, and mask the kernel's number for its format.
func (f Format) bytes() int { return map[Format]int{S16: 2, S24in3: 3, S32: 4, S24low: 4}[f] }
func (f Format) mask() uint { return map[Format]uint{S16: 2, S24in3: 32, S32: 10, S24low: 10}[f] }

// Known says whether there is such a format.
func (f Format) Known() bool { return f == "" || f.bytes() != unknown }

// value reads a sample as -1 to 1.
func (f Format) value(b []byte) float32 {
	switch f {
	case S24in3:
		return float32(int32(uint32(b[0])<<8|uint32(b[1])<<16|uint32(b[2])<<24)>>8) / (1 << 23)
	case S32:
		return float32(float64(int32(binary.LittleEndian.Uint32(b))) / (1 << 31))
	case S24low:
		return float32(int32(binary.LittleEndian.Uint32(b)<<8)>>8) / (1 << 23)
	}
	return float32(int16(binary.LittleEndian.Uint16(b))) / (1 << 15)
}

func (f Format) put(b []byte, v float32) {
	x := max(min(float64(v), 1), -1)
	switch f {
	case S24in3:
		n := uint32(int32(math.Round(x * (1<<23 - 1))))
		b[0], b[1], b[2] = byte(n), byte(n>>8), byte(n>>16)
	case S32:
		binary.LittleEndian.PutUint32(b, uint32(int32(math.Round(x*(1<<31-1)))))
	case S24low:
		binary.LittleEndian.PutUint32(b, uint32(int32(math.Round(x*(1<<23-1)))))
	default:
		binary.LittleEndian.PutUint16(b, uint16(int16(math.Round(x*(1<<15-1)))))
	}
}

// Wire is a sound device's own form.
type Wire struct {
	Format   Format
	Rate     int
	Channels int
	Use      []int  // a microphone's: which channels are heard, as their average; none means all
	Buffer   [2]int // the least and the most frames the driver's buffer may have; 0 leaves it to the driver
	Period   int    // frames between its interrupts; 0 leaves that to it as well
	Swap     bool   // a speaker's: left and right are the other way round
	Constant bool   // a speaker's: it is never let stop, see speaker.catchUp
}

func (w Wire) or(rate, channels int) Wire {
	w.Format = w.Format.or(S16)
	if w.Rate == 0 {
		w.Rate = rate
	}
	if w.Channels == 0 {
		w.Channels = channels
	}
	return w
}

// Check finds what no driver here can do. base is the rate the program works in.
func (w Wire) Check(base int) error {
	w = w.or(base, 1)
	switch {
	case !w.Format.Known():
		return fmt.Errorf("format %q is not one of s16, s24-packed, s32, s32-low", w.Format)
	case w.Rate%base != 0 || w.Rate/base > 12:
		return fmt.Errorf("%d Hz is not a small multiple of %d", w.Rate, base)
	case w.Channels < 1 || w.Channels > maxInput:
		return fmt.Errorf("%d channels", w.Channels)
	case w.Buffer[1] != 0 && w.Buffer[0] > w.Buffer[1]:
		return fmt.Errorf("a buffer of at least %d and at most %d frames", w.Buffer[0], w.Buffer[1])
	}
	for _, c := range w.Use {
		if c < 0 || c >= w.Channels {
			return fmt.Errorf("there is no channel %d in %d", c, w.Channels)
		}
	}
	return nil
}

// sieve changes a rate by a whole number, without the tones that would make.
type sieve struct {
	by   int
	taps []float32
	past []float32
	at   int
}

const reach = 12 // samples of the lower rate on each side of one

func newSieve(by int) *sieve {
	n := 2*reach*by + 1
	s := &sieve{by: by, taps: make([]float32, n), past: make([]float32, n-1)}
	sum := 0.
	t := make([]float64, n)
	for i := range t {
		x := float64(i - n/2)
		cut := .92 / float64(by) // of half the higher rate
		v := cut
		if x != 0 {
			v = math.Sin(math.Pi*cut*x) / (math.Pi * x)
		}
		p := 2 * math.Pi * float64(i) / float64(n-1)
		t[i] = v * (.42 - .5*math.Cos(p) + .08*math.Cos(2*p))
		sum += t[i]
	}
	for i := range t {
		s.taps[i] = float32(t[i] / sum)
	}
	return s
}

// down keeps one sample of every s.by, and appends them to out.
func (s *sieve) down(in, out []float32) []float32 {
	if s.by == 1 {
		return append(out, in...)
	}
	all := append(s.past, in...)
	n := len(s.taps)
	i := s.at
	for ; i+n <= len(all); i += s.by {
		v := float32(0)
		for j, t := range s.taps {
			v += t * all[i+j]
		}
		out = append(out, v)
	}
	keep := max(len(all)-(n-1), 0)
	s.at = i - keep
	s.past = append(s.past[:0:0], all[keep:]...)
	return out
}

// up puts s.by samples where there was one, and appends them to out.
func (s *sieve) up(in, out []float32) []float32 {
	if s.by == 1 {
		return append(out, in...)
	}
	need := 2 * reach
	if len(s.past) != need {
		s.past = make([]float32, need)
	}
	all := append(s.past, in...)
	for i := range in {
		for p := range s.by {
			v := float32(0)
			for j, k := p, 0; j < len(s.taps); j, k = j+s.by, k+1 {
				v += s.taps[j] * all[need+i-k]
			}
			out = append(out, v*float32(s.by))
		}
	}
	s.past = append(s.past[:0:0], all[len(in):]...)
	return out
}

// loudness is what samples are multiplied by, for a device whose chip has no volume of its own.
func loudness(level, rangeDB float64) float32 {
	if level <= 0 {
		return 0
	}
	return float32(math.Pow(10, -rangeDB*(1-min(level, 1))/20))
}
