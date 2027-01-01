package linux

import (
	"image"
	"math"
	"runtime"
	"sync"
)

// From a sensor's raw picture to one that can be looked at.

// point is one value of a packed line, of 1023: four of them are in five bytes, the lowest bits first.
func point(line []byte, x int) int {
	i := x / 4 * 5
	switch x & 3 {
	case 0:
		return int(line[i]) | int(line[i+1]&3)<<8
	case 1:
		return int(line[i+1])>>2 | int(line[i+2]&15)<<6
	case 2:
		return int(line[i+2])>>4 | int(line[i+3]&63)<<4
	}
	return int(line[i+3])>>6 | int(line[i+4])<<2
}

// cell is the color of four points, two and two: red, both greens together, blue.
func (c Camera) cell(a, b []byte, x int) (r, g, bl int) {
	p, q, s, t := point(a, x), point(a, x+1), point(b, x), point(b, x+1)
	switch c.First {
	case "bggr":
		return t, q + s, p
	case "gbrg":
		return s, p + t, q
	case "grbg":
		return q, p + t, s
	}
	return p, q + s, t
}

const (
	aim   = 290. // how light the middle of a picture is meant to be, of 1023
	short = 4    // lines
)

// exposer keeps the pictures light enough: a longer exposure first, and gain, which is noise, last.
type exposer struct {
	Camera
	set    func(lines int, gain float64)
	lines  int
	gain   float64
	settle int
}

func (e *exposer) begin() {
	e.lines, e.gain, e.settle = e.Lines/2, 2, 3
	e.set(e.lines, e.gain)
}

// look measures a picture and says whether it is right as it is.
func (e *exposer) look(raw []byte) bool {
	if e.settle > 0 { // a change takes two pictures to show
		e.settle--
		return false
	}
	is := e.meter(raw)
	ratio := aim / max(is, 1)
	if ratio > .88 && ratio < 1.14 {
		return true
	}
	want := float64(e.lines) * e.gain * min(max(ratio, .4), 2.5)
	lines := int(min(max(want, short), float64(e.Lines)))
	gain := min(max(want/float64(e.Lines), 1), e.Most)
	if lines == e.lines && math.Abs(gain-e.gain) < .02 {
		return true // it can do no more
	}
	e.lines, e.gain, e.settle = lines, gain, 3
	e.set(lines, gain)
	return false
}

// meter is how light a picture is. The middle counts for more than the edges, and a window for little.
func (e *exposer) meter(raw []byte) float64 {
	const cols, rows = 8, 6
	var sum, n [rows][cols]float64
	row, green := e.row(), 1
	if e.First[0] == 'g' {
		green = 0
	}
	for y := 0; y+1 < e.Size[1]; y += 16 {
		for x := 0; x+4 <= e.Size[0]; x += 16 {
			zy, zx := y*rows/e.Size[1], x*cols/e.Size[0]
			sum[zy][zx] += max(float64(point(raw[y*row:], x+green)-e.Black), 0)
			n[zy][zx]++
		}
	}
	all, weights := 0., 0.
	for y := range rows {
		for x := range cols {
			if n[y][x] == 0 {
				continue
			}
			is, dx, dy := sum[y][x]/n[y][x], (float64(x)+.5)/cols*2-1, (float64(y)+.5)/rows*2-1
			w := 1 + 3*math.Exp(-(dx*dx+dy*dy)/.35)
			if is > 870 {
				w *= .15
			}
			all, weights = all+w*is, weights+w
		}
	}
	return all / max(weights, 1)
}

// tones are what each value becomes, for red, green and blue, on the scale of two greens together.
func (c Camera) tones(raw []byte) *[3][2048]uint8 {
	var hist, middle [2048]int
	var sum [3]float64
	n, half, row, w, h := 0, 0, c.row(), c.Size[0], c.Size[1]
	for y := 0; y+1 < h; y += 8 {
		a, b := raw[y*row:], raw[(y+1)*row:]
		for x := 0; x+1 < w; x += 8 {
			r, g, bl := c.cell(a, b, x)
			sum[0], sum[1], sum[2] = sum[0]+float64(2*r), sum[1]+float64(g), sum[2]+float64(2*bl)
			hist[g]++
			n++
			if x > w/4 && x < w*3/4 && y > h/4 && y < h*3/4 {
				middle[g]++
				half++
			}
		}
	}
	at := func(h *[2048]int, k int) int {
		for v, seen := 0, 0; v < len(h); v++ {
			if seen += h[v]; seen >= k {
				return v
			}
		}
		return len(h) - 1
	}
	floor := 2 * c.Black
	white := max(at(&hist, n*99/100), floor+(2046-floor)/8) // the dark stays dark, or it would be all noise
	black := max(min(at(&hist, n/1000), floor+16, floor+(white-floor)/4), 0)
	// A window behind somebody takes most of the range: raise what is in the middle then.
	bend := 1.8
	if r := float64(white-floor) / float64(max(at(&middle, half/2)-floor, 1)); r > 3 {
		bend += min(.45*math.Log2(r/3), .9)
	}
	gain := [3]float64{1, 1, 1}
	if g := sum[1]/float64(n) - float64(floor); g > 1 { // on average a room is gray
		for i := 0; i < 3; i += 2 {
			gain[i] = min(max(g/max(sum[i]/float64(n)-float64(floor), 1), .4), 4)
		}
	}
	out := new([3][2048]uint8)
	for i := range out {
		for v := range out[i] {
			f := float64(v-black) * gain[i] / float64(max(white-black, 1))
			out[i][v] = uint8(math.Pow(min(max(f, 0), 1), 1/bend)*255 + .5)
		}
	}
	return out
}

// develop makes a picture half as wide and high, one point of every four.
func (c Camera) develop(raw []byte) *image.RGBA {
	t, row, w, h := c.tones(raw), c.row(), c.Size[0]/2, c.Size[1]/2
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	n := min(runtime.GOMAXPROCS(0), 4)
	var all sync.WaitGroup
	for i := range n {
		all.Add(1)
		go func() {
			defer all.Done()
			for y := h * i / n; y < h*(i+1)/n; y++ {
				a, b, to := raw[2*y*row:], raw[(2*y+1)*row:], m.Pix[y*m.Stride:]
				for x := range w {
					r, g, bl := c.cell(a, b, 2*x)
					to[4*x], to[4*x+1], to[4*x+2], to[4*x+3] = t[0][2*r], t[1][g], t[2][2*bl], 255
				}
			}
		}()
	}
	all.Wait()
	return m
}
