package voice

import (
	"math"
	"testing"
	"time"

	"github.com/bruhautomation/igor/internal/beam"
)

// pair are two microphones that hear the same tone.
type pair struct {
	each [][]float32
	at   int
}

func (p *pair) Count() int        { return 2 }
func (p *pair) Each() [][]float32 { return p.each }
func (p *pair) Close() error      { return nil }
func (p *pair) Read(b []int16) (time.Time, error) {
	p.each = [][]float32{make([]float32, len(b)), make([]float32, len(b))}
	for i := range b {
		v := 8000 * math.Sin(2*math.Pi*300*float64(p.at)/16000)
		p.each[0][i], p.each[1][i], b[i] = float32(v), float32(v), int16(v)
		p.at++
	}
	return time.Now(), nil
}

// From the average to the beam and back there is no click, no gap and no echo of what was before.
func TestFocus(t *testing.T) {
	p := &pair{}
	f, b := newFocus(p), make([]int16, 320)
	var all []int16
	ons := 0
	for n := range 120 {
		_, _ = p.Read(b)
		f.listen(b, func([]int16) {})
		all = append(all, f.turn(b, n < 100, n/20%2 == 1, n%7 == 0)...)
		if f.on {
			ons++
		}
	}
	if ons < 30 || f.on {
		t.Errorf("the beam was heard %d times", ons)
	}
	for i := 1000; i < len(all); i++ {
		if want := 8000 * math.Sin(2*math.Pi*300*float64(i-beam.Delay)/16000); math.Abs(float64(all[i])-want) > 200 {
			t.Fatalf("sample %d, in piece %d, is %d and not %.0f", i, i/320, all[i], want)
		}
	}
	f.listen(b, func(b []int16) { b[3] += 1000 })
	if d := p.each[1][3] - float32(8000*math.Sin(2*math.Pi*300*float64(p.at-317)/16000)); d < 990 || d > 1010 {
		t.Errorf("a test is not heard by each microphone: %v", d)
	}
	if Several(nil) || newFocus(nil).count() != 1 || &newFocus(nil).turn(b, true, true, false)[0] != &b[0] {
		t.Error("one microphone is not left alone")
	}
}
