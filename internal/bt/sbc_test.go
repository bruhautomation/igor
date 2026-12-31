package bt

import (
	"encoding/binary"
	"math"
	"os"
	"testing"
)

// What another program makes of the same pieces: joint and plain stereo, one channel, few bands.
func TestSBC(t *testing.T) {
	for _, name := range []string{"a", "b", "c", "d"} {
		b, err := os.ReadFile("testdata/" + name + ".sbc")
		if err != nil {
			t.Fatal(err)
		}
		w, err := os.ReadFile("testdata/" + name + ".pcm")
		if err != nil {
			t.Fatal(err)
		}
		var d SBC
		var got []int16
		for len(b) > 0 {
			pcm, used, hz, err := d.Next(b)
			if err != nil || hz < 44100 {
				t.Fatal(name, len(got), hz, err)
			}
			got, b = append(got, pcm...), b[used:]
		}
		if 2*len(got) != len(w) {
			t.Fatalf("%s: %d values instead of %d", name, len(got), len(w)/2)
		}
		var sig, off float64
		for i, v := range got {
			x := float64(int16(binary.LittleEndian.Uint16(w[2*i:])))
			sig += x * x
			off += (x - float64(v)) * (x - float64(v))
		}
		if db := 10 * math.Log10(sig/off); db < 60 {
			t.Errorf("%s: only %.1f dB like the other program's", name, db)
		} else {
			t.Logf("%s: %.1f dB", name, db)
		}
	}
	if _, _, _, err := new(SBC).Next([]byte{0x9c, 0xff, 255, 0, 1}); err == nil {
		t.Error("it takes nonsense")
	}
}

func FuzzSBC(f *testing.F) {
	b, _ := os.ReadFile("testdata/a.sbc")
	f.Add(b[:200])
	f.Fuzz(func(t *testing.T, b []byte) {
		var d SBC
		if _, used, _, err := d.Next(b); err == nil && used > len(b) {
			t.Fatal("too much")
		}
	})
}
