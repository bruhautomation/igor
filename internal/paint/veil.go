package paint

import "image"

// Veil is a small picture of light that is laid over a larger place: soft shapes cost little this way.
// Its dots are red, green, blue and how much they cover, of 65280, the colors already times that.
type Veil struct {
	W, H int
	Dots [][4]uint16
}

// Size makes it as large as asked, and answers it.
func (v *Veil) Size(w, h int) *Veil {
	w, h = max(w, 2), max(h, 2)
	if v.W != w || v.H != h {
		v.W, v.H, v.Dots = w, h, make([][4]uint16, w*h)
	}
	return v
}

// Each fills it: do gives the light of a dot, by its number and where it is, 0 to 1 both ways.
func (v *Veil) Each(do func(i int, x, y float32) Ink) {
	Each(image.Rect(0, 0, v.W*4, v.H), func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			fy := float32(y) / float32(v.H-1)
			for x := range v.W {
				k := do(y*v.W+x, float32(x)/float32(v.W-1), fy)
				a := Clamp(k.A)
				v.Dots[y*v.W+x] = [4]uint16{uint16(float32(k.R) * a * 256), uint16(float32(k.G) * a * 256), uint16(float32(k.B) * a * 256), uint16(a * 65280)}
			}
		}
	})
}

// noise keeps slow changes of color from showing as bands.
var noise = [4][4]uint32{{0, 128, 32, 160}, {192, 64, 224, 96}, {48, 176, 16, 144}, {240, 112, 208, 80}}

// Veil lays one over a rectangle, as large as that.
func (c *Canvas) Veil(r image.Rectangle, v *Veil) {
	in := r.Intersect(c.Clip)
	if in.Empty() || r.Dx() < 2 || r.Dy() < 2 {
		return
	}
	sx, sy := (v.W-1)<<16/(r.Dx()-1), (v.H-1)<<16/(r.Dy()-1)
	Each(in, func(y0, y1 int) {
		line := make([][4]uint32, v.W)
		for y := y0; y < y1; y++ {
			at := (y - r.Min.Y) * sy
			j, f := at>>16, uint32(at&0xffff)>>8
			up, low := v.Dots[j*v.W:(j+1)*v.W], v.Dots[min(j+1, v.H-1)*v.W:]
			for i := range line {
				for k := range 4 {
					line[i][k] = (uint32(up[i][k])*(256-f) + uint32(low[i][k])*f) >> 8
				}
			}
			row, n := c.row(y), &noise[y&3]
			for x, at := in.Min.X, (in.Min.X-r.Min.X)*sx; x < in.Max.X; x, at = x+1, at+sx {
				i, f := at>>16, uint32(at&0xffff)>>8
				p, q := &line[i], &line[min(i+1, v.W-1)]
				a := (p[3]*(256-f) + q[3]*f) >> 8
				if a < 64 {
					continue
				}
				d, z, left := row[x], n[x&3], 65280-a
				cr := ((d&255)*left>>8*257>>8 + (p[0]*(256-f)+q[0]*f)>>8 + z) >> 8
				cg := ((d>>8&255)*left>>8*257>>8 + (p[1]*(256-f)+q[1]*f)>>8 + z) >> 8
				cb := ((d>>16&255)*left>>8*257>>8 + (p[2]*(256-f)+q[2]*f)>>8 + z) >> 8
				row[x] = min(cr, 255) | min(cg, 255)<<8 | min(cb, 255)<<16 | 0xff000000
			}
		}
	})
}

// Turned is a color with its hue turned by so many degrees, as light as before.
func Turned(k Ink, by float32) Ink {
	r, g, b := float32(k.R)/255, float32(k.G)/255, float32(k.B)/255
	hi, lo := max(r, g, b), min(r, g, b)
	if hi == lo {
		return k
	}
	var h float32
	switch d := hi - lo; hi {
	case r:
		h = (g - b) / d
	case g:
		h = 2 + (b-r)/d
	default:
		h = 4 + (r-g)/d
	}
	h += by / 60
	for h < 0 {
		h += 6
	}
	for h >= 6 {
		h -= 6
	}
	of := func(n float32) uint8 { // how much of one of the three there is at a hue
		for n < 0 {
			n += 6
		}
		for n >= 6 {
			n -= 6
		}
		return uint8((lo+(hi-lo)*Clamp(min(n, 4-n)))*255 + .5)
	}
	return Ink{of(h + 2), of(h), of(h - 2 + 6), k.A}
}
