package bt

import (
	"errors"
	"math"
)

// The one way to pack sound that every phone and every speaker knows: SBC. A piece of sound is split into four or
// eight bands, and each band gets as many bits as it needs.

// The filter that puts the bands together again: the standard's own numbers.
var (
	proto4 = [40]float32{
		0, 5.36548976e-04, 1.49188357e-03, 2.73370904e-03, 3.83720193e-03, 3.89205149e-03, 1.86581691e-03, -3.06012286e-03,
		1.09137620e-02, 2.04385087e-02, 2.88757392e-02, 3.21939290e-02, 2.58767811e-02, 6.13245186e-03, -2.88217274e-02, -7.76463494e-02,
		1.35593274e-01, 1.94987841e-01, 2.46636662e-01, 2.81828203e-01, 2.94315332e-01, 2.81828203e-01, 2.46636662e-01, 1.94987841e-01,
		-1.35593274e-01, -7.76463494e-02, -2.88217274e-02, 6.13245186e-03, 2.58767811e-02, 3.21939290e-02, 2.88757392e-02, 2.04385087e-02,
		-1.09137620e-02, -3.06012286e-03, 1.86581691e-03, 3.89205149e-03, 3.83720193e-03, 2.73370904e-03, 1.49188357e-03, 5.36548976e-04,
	}
	proto8 = [80]float32{
		0, 1.56575398e-04, 3.43256425e-04, 5.54620202e-04, 8.23919506e-04, 1.13992507e-03, 1.47640169e-03, 1.78371725e-03,
		2.01182542e-03, 2.10371989e-03, 1.99454554e-03, 1.61656283e-03, 9.02154502e-04, -1.78805361e-04, -1.64973098e-03, -3.49717454e-03,
		5.65949473e-03, 8.02941163e-03, 1.04584443e-02, 1.27472335e-02, 1.46525263e-02, 1.59045603e-02, 1.62208471e-02, 1.53184106e-02,
		1.29371806e-02, 8.85757540e-03, 2.92408442e-03, -4.91578024e-03, -1.46404076e-02, -2.61098752e-02, -3.90751381e-02, -5.31873032e-02,
		6.79989431e-02, 8.29847578e-02, 9.75753918e-02, 1.11196689e-01, 1.23264548e-01, 1.33264415e-01, 1.40753505e-01, 1.45389847e-01,
		1.46955068e-01, 1.45389847e-01, 1.40753505e-01, 1.33264415e-01, 1.23264548e-01, 1.11196689e-01, 9.75753918e-02, 8.29847578e-02,
		-6.79989431e-02, -5.31873032e-02, -3.90751381e-02, -2.61098752e-02, -1.46404076e-02, -4.91578024e-03, 2.92408442e-03, 8.85757540e-03,
		1.29371806e-02, 1.53184106e-02, 1.62208471e-02, 1.59045603e-02, 1.46525263e-02, 1.27472335e-02, 1.04584443e-02, 8.02941163e-03,
		-5.65949473e-03, -3.49717454e-03, -1.64973098e-03, -1.78805361e-04, 9.02154502e-04, 1.61656283e-03, 1.99454554e-03, 2.10371989e-03,
		2.01182542e-03, 1.78371725e-03, 1.47640169e-03, 1.13992507e-03, 8.23919506e-04, 5.54620202e-04, 3.43256425e-04, 1.56575398e-04,
	}
	// How well each band is heard, by the rate: 16, 32, 44.1 and 48 kHz.
	loud4 = [4][4]int{{-1, 0, 0, 0}, {-2, 0, 0, 1}, {-2, 0, 0, 1}, {-2, 0, 0, 1}}
	loud8 = [4][8]int{{-2, 0, 0, 0, 0, 0, 0, 1}, {-3, 0, 0, 0, 0, 0, 1, 2}, {-4, 0, 0, 0, 0, 0, 1, 2}, {-4, 0, 0, 0, 0, 0, 1, 2}}

	turn4 = turns(4)
	turn8 = turns(8)
)

func turns(m int) []float32 {
	out := make([]float32, 2*m*m)
	for k := range 2 * m {
		for i := range m {
			out[k*m+i] = float32(math.Cos((float64(i) + .5) * float64(k+m/2) * math.Pi / float64(m)))
		}
	}
	return out
}

var rates = [4]int{16000, 32000, 44100, 48000}

var errSBC = errors.New("bluetooth: this is not sound")

// SBC unpacks a stream. It remembers the end of each piece for the beginning of the next.
type SBC struct {
	v   [2][160]float32
	at  [2]int
	pcm []int16
}

// Next unpacks one piece from b. It gives two channels, how many bytes it used, and the rate.
func (d *SBC) Next(b []byte) (pcm []int16, used, rate int, err error) {
	if len(b) < 4 || b[0] != 0x9c {
		return nil, 0, 0, errSBC
	}
	freq, blocks, mode, snr, bands, pool := int(b[1]>>6), 4*(int(b[1]>>4&3)+1), b[1]>>2&3, b[1]&2 != 0, 4+4*int(b[1]&1), int(b[2])
	chans, joint := 2, mode == 3
	if mode == 0 {
		chans = 1
	}
	most := 16 * bands
	if mode >= 2 {
		most = 32 * bands
	}
	if pool > most || pool > 250 {
		return nil, 0, 0, errSBC
	}
	bits := 4 * bands * chans // the scale factors
	switch {
	case mode < 2:
		bits += blocks * chans * pool
	default:
		bits += blocks * pool
	}
	if joint {
		bits += bands
	}
	size := 4 + (bits+7)/8
	if len(b) < size {
		return nil, 0, 0, errSBC
	}
	r := &bitReader{b: b[:size], at: 32}
	var mixed [8]bool
	if joint {
		for i := range bands {
			mixed[i] = r.take(1) == 1
		}
		mixed[bands-1] = false
	}
	var scale [2][8]int
	for c := range chans {
		for i := range bands {
			scale[c][i] = r.take(4)
		}
	}
	if sum(b, r.at) != b[3] {
		return nil, 0, 0, errSBC
	}
	var share [2][8]int
	if mode < 2 {
		for c := range chans {
			allot(share[c:c+1], scale[c:c+1], freq, bands, pool, snr)
		}
	} else {
		allot(share[:], scale[:], freq, bands, pool, snr)
	}
	if n := blocks * bands * 2; cap(d.pcm) < n {
		d.pcm = make([]int16, n)
	} else {
		d.pcm = d.pcm[:n]
	}
	for block := range blocks {
		var s [2][8]float32
		for c := range chans {
			for i := range bands {
				if n := share[c][i]; n > 0 {
					q, levels := r.take(n), float32(int(1)<<n-1)
					s[c][i] = float32(int(2)<<scale[c][i]) * ((float32(q)*2+1)/levels - 1)
				}
			}
		}
		for i := range bands {
			if mixed[i] {
				s[0][i], s[1][i] = s[0][i]+s[1][i], s[0][i]-s[1][i]
			}
		}
		for c := range chans {
			d.join(c, bands, s[c][:bands], d.pcm[2*block*bands+c:])
		}
		if chans == 1 {
			for i := range bands {
				p := 2 * (block*bands + i)
				d.pcm[p+1] = d.pcm[p]
			}
		}
	}
	return d.pcm, size, rates[freq], nil
}

// join makes sound of one block's bands.
func (d *SBC) join(c, m int, s []float32, out []int16) {
	proto, turn := proto8[:], turn8
	if m == 4 {
		proto, turn = proto4[:], turn4
	}
	v, n := &d.v[c], 20*m
	at := (d.at[c] - 2*m + n) % n
	d.at[c] = at
	for k := range 2 * m {
		var x float32
		for i, w := range turn[k*m : k*m+m] {
			x += w * s[i]
		}
		v[at+k] = x
	}
	for j := range m {
		var x float32
		for i := range 5 {
			p := (at + i*4*m + j) % n
			q := (at + i*4*m + 3*m + j) % n
			x -= v[p]*proto[2*i*m+j]*float32(m) + v[q]*proto[(2*i+1)*m+j]*float32(m)
		}
		out[2*j] = int16(max(-32768, min(32767, math.Round(float64(x)))))
	}
}

// allot gives the bands their bits, the same way the other side did.
func allot(share, scale [][8]int, freq, bands, pool int, snr bool) {
	var need [2][8]int
	top := 0
	for c := range scale {
		for i := range bands {
			n := scale[c][i]
			if !snr {
				l := loud8[freq][i]
				if bands == 4 {
					l = loud4[freq][i]
				}
				if n == 0 {
					n = -5
				} else if n -= l; n > 0 {
					n /= 2
				}
			}
			need[c][i] = n
			top = max(top, n)
		}
	}
	count, slice, cut := 0, 0, top+1
	for {
		cut--
		count += slice
		slice = 0
		for c := range scale {
			for i := range bands {
				if n := need[c][i]; n > cut+1 && n < cut+16 {
					slice++
				} else if n == cut+1 {
					slice += 2
				}
			}
		}
		if count+slice >= pool {
			break
		}
	}
	if count+slice == pool {
		count += slice
		cut--
	}
	for c := range scale {
		for i := range bands {
			if n := need[c][i]; n < cut+2 {
				share[c][i] = 0
			} else {
				share[c][i] = min(n-cut, 16)
			}
		}
	}
	for i := 0; count < pool && i < bands; i++ {
		for c := range scale {
			if count >= pool {
				break
			}
			if share[c][i] >= 2 && share[c][i] < 16 {
				share[c][i]++
				count++
			} else if need[c][i] == cut+1 && pool > count+1 {
				share[c][i] = 2
				count += 2
			}
		}
	}
	for i := 0; count < pool && i < bands; i++ {
		for c := range scale {
			if count >= pool {
				break
			}
			if share[c][i] < 16 {
				share[c][i]++
				count++
			}
		}
	}
}

// sum is the check over the head: the second and third byte, and what comes after the fourth.
func sum(b []byte, bits int) byte {
	crc := byte(0x0f)
	add := func(at int) {
		bit := b[at/8]>>(7-at%8)&1 ^ crc>>7
		crc <<= 1
		if bit == 1 {
			crc ^= 0x1d
		}
	}
	for i := 8; i < 24; i++ {
		add(i)
	}
	for i := 32; i < bits; i++ {
		add(i)
	}
	return crc
}

type bitReader struct {
	b  []byte
	at int
}

func (r *bitReader) take(n int) (v int) {
	for range n {
		v = v<<1 | int(r.b[r.at/8]>>(7-r.at%8)&1)
		r.at++
	}
	return v
}
