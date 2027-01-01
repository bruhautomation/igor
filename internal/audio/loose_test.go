package audio

import (
	"math"
	"testing"
	"time"
)

// A phone's clock that runs a little fast or slow, and packets that come unevenly: a clean tone stays one.
func TestLoose(t *testing.T) {
	for _, off := range []float64{1, 1.0005, .9995} {
		l := &Loose{}
		if l.Fill(make([]int16, 960), time.Now()) {
			t.Fatal("plays before it begins")
		}
		l.Begin()
		n, sent := 0, 0.
		var out []float64
		dry := 0
		for piece := range 6000 { // a minute
			sent += 441 * off
			if piece%4 == 3 { // several at once, as over the air
				b := make([]int16, 0, 4000)
				for ; float64(n) < sent; n++ {
					v := int16(12000 * math.Sin(2*math.Pi*1000*float64(n)/44100))
					b = append(b, v, -v)
				}
				l.Put(b, 44100)
			}
			p := make([]int16, 960)
			if !l.Fill(p, time.Now()) {
				t.Fatal("it stopped")
			}
			if piece > 1000 {
				if p[100] == 0 && p[102] == 0 && p[104] == 0 {
					dry++
				}
				for i := 0; i < len(p); i += 2 {
					if p[i]+p[i+1] > 1 || p[i]+p[i+1] < -1 {
						t.Fatal("the channels are mixed up")
					}
					out = append(out, float64(p[i]))
				}
			}
		}
		if dry > 0 {
			t.Errorf("%v: %d gaps", off, dry)
		}
		// A sine is what is left of its two neighbours by one number; what does not fit is noise.
		var c, s2, noise, sig float64
		for i := 1; i < len(out)-1; i++ {
			c += out[i] * (out[i-1] + out[i+1])
			s2 += out[i] * out[i]
		}
		c /= s2
		for i := 1; i < len(out)-1; i++ {
			e := out[i-1] + out[i+1] - c*out[i]
			noise += e * e
			sig += out[i] * out[i]
		}
		if db := 10 * math.Log10(sig/noise); db < 55 {
			t.Errorf("%v: %.0f dB", off, db)
		} else {
			t.Logf("%v: %.0f dB, waits %.0f ms", off, db, l.level*1000)
		}
	}
}
