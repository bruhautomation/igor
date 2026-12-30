// Package paint draws OpenIgor's screens: smooth shapes, glows, words and icons, straight onto a canvas,
// quick enough for an old tablet's processor without its graphics chip.
package paint

import (
	"image"
	"math"
	"runtime"
	"sync"
	"unsafe"
)

// Ink is a color and how much of it, 0 to 1.
type Ink struct {
	R, G, B uint8
	A       float32
}

// Hex is a solid color, 0xRRGGBB.
func Hex(v uint32) Ink { return Ink{uint8(v >> 16), uint8(v >> 8), uint8(v), 1} }

// At is the same color, thinner.
func (k Ink) At(a float32) Ink { k.A *= a; return k }

// Mix is a color t of the way from a to b.
func Mix(a, b Ink, t float32) Ink {
	t = Clamp(t)
	f := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t + .5) }
	return Ink{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), a.A + (b.A-a.A)*t}
}

// Clamp keeps a number between 0 and 1.
func Clamp(v float32) float32 { return min(max(v, 0), 1) }

// Canvas is an opaque picture being drawn. Nothing is drawn outside Clip.
type Canvas struct {
	*image.RGBA
	Clip image.Rectangle
}

// New is a black canvas.
func New(w, h int) *Canvas {
	c := &Canvas{RGBA: image.NewRGBA(image.Rect(0, 0, w, h))}
	c.Clip = c.Rect
	for i := 3; i < len(c.Pix); i += 4 {
		c.Pix[i] = 255
	}
	return c
}

// On draws on a picture there is.
func On(m *image.RGBA) *Canvas { return &Canvas{m, m.Rect} }

// In is the same canvas, drawing only inside r.
func (c *Canvas) In(r image.Rectangle) *Canvas { return &Canvas{c.RGBA, c.Clip.Intersect(r)} }

// W and H are its size.
func (c *Canvas) W() int { return c.Rect.Dx() }
func (c *Canvas) H() int { return c.Rect.Dy() }

func (c *Canvas) row(y int) []uint32 {
	i := y * c.Stride
	return unsafe.Slice((*uint32)(unsafe.Pointer(&c.Pix[i])), c.Rect.Dx())
}

// Each shares rows out over the processors, when there are enough of them to be worth it.
func Each(r image.Rectangle, do func(y0, y1 int)) {
	n := min(runtime.NumCPU(), 4)
	if r.Empty() {
		return
	}
	if r.Dx()*r.Dy() < 30000 || n < 2 {
		do(r.Min.Y, r.Max.Y)
		return
	}
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() { defer wg.Done(); do(r.Min.Y+r.Dy()*i/n, r.Min.Y+r.Dy()*(i+1)/n) }()
	}
	wg.Wait()
}

func pack(k Ink) uint32 { return uint32(k.R) | uint32(k.G)<<8 | uint32(k.B)<<16 | 0xff000000 }

// over lays s on d, a of 256.
func over(d, s, a uint32) uint32 {
	rb := d & 0xff00ff
	g := d & 0x00ff00
	rb += ((s&0xff00ff - rb) * a) >> 8
	g += ((s&0x00ff00 - g) * a) >> 8
	return rb&0xff00ff | g&0x00ff00 | 0xff000000
}

func (c *Canvas) span(row []uint32, x0, x1 int, col, a uint32) {
	if a >= 256 {
		for i := x0; i < x1; i++ {
			row[i] = col
		}
		return
	}
	for i := x0; i < x1; i++ {
		row[i] = over(row[i], col, a)
	}
}

// Fill colors a rectangle.
func (c *Canvas) Fill(r image.Rectangle, k Ink) {
	r = r.Intersect(c.Clip)
	col, a := pack(k), uint32(k.A*256+.5)
	Each(r, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			c.span(c.row(y), r.Min.X, r.Max.X, col, a)
		}
	})
}

// Fade is a color from top to bottom over a rectangle, with a little noise so that no bands show.
func (c *Canvas) Fade(r image.Rectangle, top, bottom Ink) {
	in := r.Intersect(c.Clip)
	Each(in, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			t := float32(y-r.Min.Y) / float32(max(r.Dy()-1, 1))
			k := Mix(top, bottom, t)
			f := func(a, b uint8) float32 { return float32(a) + (float32(b)-float32(a))*t }
			fr, fg, fb := f(top.R, bottom.R), f(top.G, bottom.G), f(top.B, bottom.B)
			row := c.row(y)
			if k.A < .999 {
				c.span(row, in.Min.X, in.Max.X, pack(k), uint32(k.A*256+.5))
				continue
			}
			for x := in.Min.X; x < in.Max.X; x++ {
				n := dither[y&7][x&7]
				row[x] = uint32(fr+n) | uint32(fg+n)<<8 | uint32(fb+n)<<16 | 0xff000000
			}
		}
	})
}

// dither is the ordered pattern of thresholds between two neighboring colors.
var dither = func() (d [8][8]float32) {
	for y := range d {
		for x := range d[y] {
			v, q := 0, x^y
			for i := range 3 {
				v = v<<2 | (q>>i&1)<<1 | y>>i&1
			}
			d[y][x] = float32(v) / 64
		}
	}
	return d
}()

// shade colors every pixel of a box by how much of it a shape covers.
func (c *Canvas) shade(x0, y0, x1, y1 float32, k Ink, cover func(x, y float32) float32) {
	r := image.Rect(int(math.Floor(float64(x0))), int(math.Floor(float64(y0))), int(math.Ceil(float64(x1))), int(math.Ceil(float64(y1)))).Intersect(c.Clip)
	col, most := pack(k), k.A*256
	Each(r, func(a, b int) {
		for y := a; y < b; y++ {
			row, fy := c.row(y), float32(y)+.5
			for x := r.Min.X; x < r.Max.X; x++ {
				if v := cover(float32(x)+.5, fy); v > 0 {
					row[x] = over(row[x], col, uint32(min(v, 1)*most+.5))
				}
			}
		}
	})
}

func sqrt(v float32) float32     { return float32(math.Sqrt(float64(v))) }
func hypot(x, y float32) float32 { return sqrt(x*x + y*y) }
func abs(v float32) float32      { return float32(math.Abs(float64(v))) }

// Round is a box with round corners.
func (c *Canvas) Round(x, y, w, h, r float32, k Ink) { c.RoundFade(x, y, w, h, r, k, k) }

// RoundFade is one whose color goes from top to bottom.
func (c *Canvas) RoundFade(x, y, w, h, r float32, top, bottom Ink) {
	r = min(r, min(w, h)/2)
	in := image.Rect(int(math.Floor(float64(x))), int(math.Floor(float64(y))), int(math.Ceil(float64(x+w))), int(math.Ceil(float64(y+h)))).Intersect(c.Clip)
	cx, cy, hw, hh := x+w/2, y+h/2, w/2-r, h/2-r
	Each(in, func(a, b int) {
		for py := a; py < b; py++ {
			row, fy := c.row(py), float32(py)+.5
			k := top
			if top != bottom {
				k = Mix(top, bottom, (fy-y)/h)
			}
			col, most := pack(k), k.A*256
			dy := abs(fy-cy) - hh
			cover := func(px int) float32 {
				dx := abs(float32(px)+.5-cx) - hw
				d := min(max(dx, dy), 0) + hypot(max(dx, 0), max(dy, 0)) - r
				return Clamp(.5 - d)
			}
			// Only the ends of a row are not whole.
			l, e := in.Min.X, in.Max.X
			for l < e {
				v := cover(l)
				if v >= 1 {
					break
				}
				if v > 0 {
					row[l] = over(row[l], col, uint32(v*most+.5))
				}
				l++
			}
			for e > l {
				v := cover(e - 1)
				if v >= 1 {
					break
				}
				if v > 0 {
					row[e-1] = over(row[e-1], col, uint32(v*most+.5))
				}
				e--
			}
			c.span(row, l, e, col, uint32(most+.5))
		}
	})
}

// Edge is the outline of such a box, wide inside its edge.
func (c *Canvas) Edge(x, y, w, h, r, wide float32, k Ink) {
	r = min(r, min(w, h)/2)
	cx, cy, hw, hh := x+w/2, y+h/2, w/2-r, h/2-r
	line := func(x0, y0, x1, y1 float32) {
		c.shade(x0, y0, x1, y1, k, func(px, py float32) float32 {
			dx, dy := abs(px-cx)-hw, abs(py-cy)-hh
			d := min(max(dx, dy), 0) + hypot(max(dx, 0), max(dy, 0)) - r
			return Clamp(.5-d) - Clamp(.5-d-wide)
		})
	}
	b := max(r, wide) + 1
	if 2*b >= h {
		line(x, y, x+w, y+h)
		return
	}
	line(x, y, x+w, y+b)
	line(x, y+h-b, x+w, y+h)
	line(x, y+b, x+wide+1, y+h-b)
	line(x+w-wide-1, y+b, x+w, y+h-b)
}

// Shadow is the soft dark under a box.
func (c *Canvas) Shadow(x, y, w, h, r, soft float32, k Ink) {
	cx, cy, hw, hh := x+w/2, y+h/2, w/2-r, h/2-r
	c.shade(x-soft, y-soft, x+w+soft, y+h+soft, k, func(px, py float32) float32 {
		dx, dy := abs(px-cx)-hw, abs(py-cy)-hh
		d := min(max(dx, dy), 0) + hypot(max(dx, 0), max(dy, 0)) - r
		t := Clamp(.5 - d/(2*soft))
		return t * t * (3 - 2*t)
	})
}

// Disc is a filled circle.
func (c *Canvas) Disc(cx, cy, r float32, k Ink) {
	c.shade(cx-r-1, cy-r-1, cx+r+1, cy+r+1, k, func(x, y float32) float32 { return Clamp(r + .5 - hypot(x-cx, y-cy)) })
}

// Glow is light around a point, gone at r.
func (c *Canvas) Glow(cx, cy, r float32, k Ink) {
	in := boxOf(cx-r, cy-r, cx+r, cy+r).Intersect(c.Clip)
	q, most := 1/(r*r), k.A*256
	cr, cg, cb := float32(k.R), float32(k.G), float32(k.B)
	Each(in, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			dy := float32(y) + .5 - cy
			left := 1 - dy*dy*q
			if left <= 0 {
				continue
			}
			half := sqrt(left) * r
			row, dith := c.row(y), &dither[y&7]
			for x := max(in.Min.X, int(cx-half)); x < min(in.Max.X, int(cx+half)+1); x++ {
				dx := float32(x) + .5 - cx
				d := left - dx*dx*q
				if d <= 0 {
					continue
				}
				// The noise keeps faint light from showing as rings.
				a, n, v := d*d*most/256, dith[x&7], row[x]
				f := func(v uint32, k float32) uint32 { return uint32(float32(v) + (k-float32(v))*a + n) }
				row[x] = min(f(v&255, cr), 255) | min(f(v>>8&255, cg), 255)<<8 | min(f(v>>16&255, cb), 255)<<16 | 0xff000000
			}
		}
	})
}

// Line has round ends.
func (c *Canvas) Line(x0, y0, x1, y1, wide float32, k Ink) {
	h := wide / 2
	c.shade(min(x0, x1)-h-1, min(y0, y1)-h-1, max(x0, x1)+h+1, max(y0, y1)+h+1, k, func(x, y float32) float32 {
		return Clamp(h + .5 - toLine(x, y, x0, y0, x1, y1))
	})
}

func toLine(x, y, x0, y0, x1, y1 float32) float32 {
	dx, dy := x1-x0, y1-y0
	t := float32(0)
	if q := dx*dx + dy*dy; q > 0 {
		t = Clamp(((x-x0)*dx + (y-y0)*dy) / q)
	}
	return hypot(x-x0-t*dx, y-y0-t*dy)
}

// Lines joins points, as one shape: thin ink does not show where they meet.
func (c *Canvas) Lines(pts [][2]float32, wide float32, k Ink) {
	if len(pts) < 2 {
		return
	}
	h := wide / 2
	x0, y0, x1, y1 := pts[0][0], pts[0][1], pts[0][0], pts[0][1]
	for _, p := range pts {
		x0, y0, x1, y1 = min(x0, p[0]), min(y0, p[1]), max(x1, p[0]), max(y1, p[1])
	}
	c.shade(x0-h-1, y0-h-1, x1+h+1, y1+h+1, k, func(x, y float32) float32 {
		d := float32(1e9)
		for i := 1; i < len(pts); i++ {
			d = min(d, toLine(x, y, pts[i-1][0], pts[i-1][1], pts[i][0], pts[i][1]))
		}
		return Clamp(h + .5 - d)
	})
}

// Arc is a piece of a ring with round ends; its angles are in degrees, clockwise from the top.
func (c *Canvas) Arc(cx, cy, r, wide, from, to float32, k Ink) {
	if to <= from {
		return
	}
	h, half := wide/2, float64(to-from)/2*math.Pi/180
	mid := float64(from+to) / 2 * math.Pi / 180
	sm, cm := float32(math.Sin(mid)), float32(math.Cos(mid))
	se, ce := float32(math.Sin(min(half, math.Pi))), float32(math.Cos(min(half, math.Pi)))
	b := r + h + 1
	c.shade(cx-b, cy-b, cx+b, cy+b, k, func(x, y float32) float32 {
		dx, dy := x-cx, cy-y
		// turned so that the arc's middle is at the top, and folded over
		u, v := abs(dx*cm-dy*sm), dx*sm+dy*cm
		if half >= math.Pi || u*ce <= v*se {
			return Clamp(h + .5 - abs(hypot(u, v)-r))
		}
		return Clamp(h + .5 - hypot(u-r*se, v-r*ce))
	})
}

// Copy puts a picture on the canvas at a place, whole and opaque.
func (c *Canvas) Copy(m *image.RGBA, x, y int) {
	r := m.Rect.Sub(m.Rect.Min).Add(image.Pt(x, y)).Intersect(c.Clip)
	Each(r, func(a, b int) {
		for py := a; py < b; py++ {
			s := (py-y)*m.Stride + (r.Min.X-x)*4
			d := py*c.Stride + r.Min.X*4
			copy(c.Pix[d:d+r.Dx()*4], m.Pix[s:s+r.Dx()*4])
		}
	})
}

// Blend lays an opaque picture over the canvas, a of it.
func (c *Canvas) Blend(m *image.RGBA, x, y int, a float32) {
	if a >= .997 {
		c.Copy(m, x, y)
		return
	}
	if a <= 0 {
		return
	}
	c.Cross(c.RGBA, 0, 0, m, x, y, a)
}

// Cross is one opaque picture going over into another, a of the way.
func (c *Canvas) Cross(m *image.RGBA, mx, my int, o *image.RGBA, ox, oy int, a float32) {
	n := min(uint32(Clamp(a)*256+.5), 255)
	r := m.Rect.Sub(m.Rect.Min).Add(image.Pt(mx, my)).Intersect(o.Rect.Sub(o.Rect.Min).Add(image.Pt(ox, oy))).Intersect(c.Clip)
	if r.Empty() {
		return
	}
	if n == 0 {
		c.In(r).Copy(m, mx, my)
		return
	}
	line := func(m *image.RGBA, x, y int) []uint32 {
		return unsafe.Slice((*uint32)(unsafe.Pointer(&m.Pix[(r.Min.Y-y)*m.Stride+(r.Min.X-x)*4])), r.Dx())
	}
	Each(r, func(p, q int) {
		for py := p; py < q; py++ {
			dy := (py - r.Min.Y)
			d, u, v := c.row(py)[r.Min.X:r.Max.X], line(m, mx, my-dy), line(o, ox, oy-dy)
			j := 0
			if eight := len(d) / 8; quickBlend && eight > 0 {
				blendRow(&d[0], &u[0], &v[0], eight, uint64(n))
				j = eight * 8
			}
			for ; j < len(d); j++ {
				d[j] = over(u[j], v[j], n)
			}
		}
	})
}

// ShadowMask is a shadow kept, for where it is laid again and again. It reaches soft beyond w and h.
func ShadowMask(w, h, r, soft float32) *image.Alpha {
	c := New(int(w+2*soft)+1, int(h+2*soft)+1)
	c.Fill(c.Rect, Ink{A: 1})
	c.Shadow(soft, soft, w, h, r, soft, Ink{R: 255, G: 255, B: 255, A: 1})
	m := image.NewAlpha(c.Rect)
	for i := range m.Pix {
		m.Pix[i] = c.Pix[i*4]
	}
	return m
}

// Mask lays a color on the canvas through a mask.
func (c *Canvas) Mask(m *image.Alpha, x, y int, k Ink) {
	r := m.Rect.Add(image.Pt(x, y)).Intersect(c.Clip)
	col, most := pack(k), uint32(k.A*256+.5)
	for py := r.Min.Y; py < r.Max.Y; py++ {
		i := m.PixOffset(r.Min.X-x, py-y)
		src, dst := m.Pix[i:i+r.Dx()], c.row(py)[r.Min.X:r.Max.X]
		for j, v := range src {
			if v != 0 {
				dst[j] = over(dst[j], col, (uint32(v)+uint32(v)>>7)*most>>8)
			}
		}
	}
}

// Scale draws a picture into a box, smoothly: from is the piece of it that is shown, in its pixels.
func (c *Canvas) Scale(m *image.RGBA, to image.Rectangle, x0, y0, x1, y1 float32) {
	r := to.Intersect(c.Clip)
	kx, ky := (x1-x0)/float32(to.Dx()), (y1-y0)/float32(to.Dy())
	w, h := m.Rect.Dx(), m.Rect.Dy()
	if w < 2 || h < 2 {
		return
	}
	stride := m.Stride / 4
	src := unsafe.Slice((*uint32)(unsafe.Pointer(&m.Pix[0])), len(m.Pix)/4)
	Each(r, func(a, b int) {
		for y := a; y < b; y++ {
			fy := min(max(y0+(float32(y-to.Min.Y)+.5)*ky-.5, 0), float32(h)-1.001)
			iy := int(fy)
			ty := uint32((fy - float32(iy)) * 256)
			r0, r1 := src[iy*stride:iy*stride+w], src[(iy+1)*stride:(iy+1)*stride+w]
			dst := c.row(y)
			at := int((x0 + (float32(r.Min.X-to.Min.X)+.5)*kx - .5) * 65536)
			step, most := int(kx*65536), (w-1)<<16-1
			for x := r.Min.X; x < r.Max.X; x++ {
				p := min(max(at, 0), most)
				i, tx := p>>16, uint32(p>>8&255)
				u := over(r0[i], r0[i+1], tx)
				v := over(r1[i], r1[i+1], tx)
				dst[x] = over(u, v, ty)
				at += step
			}
		}
	})
}

// Shrink makes a picture smaller by averaging, or the size it is asked, for one that will be shown long.
func Shrink(m *image.RGBA, w, h int) *image.RGBA {
	for m.Rect.Dx() >= 2*w && m.Rect.Dy() >= 2*h && w > 0 && h > 0 {
		half := image.NewRGBA(image.Rect(0, 0, m.Rect.Dx()/2, m.Rect.Dy()/2))
		src := m
		Each(half.Rect, func(a, b int) {
			for y := a; y < b; y++ {
				p, q, d := src.Pix[2*y*src.Stride:], src.Pix[(2*y+1)*src.Stride:], half.Pix[y*half.Stride:]
				for x := range half.Rect.Dx() {
					for k := range 4 {
						d[4*x+k] = uint8((uint(p[8*x+k]) + uint(p[8*x+4+k]) + uint(q[8*x+k]) + uint(q[8*x+4+k]) + 2) / 4)
					}
				}
			}
		})
		m = half
	}
	out := New(w, h)
	out.Scale(m, out.Rect, 0, 0, float32(m.Rect.Dx()), float32(m.Rect.Dy()))
	return out.RGBA
}

// Soften blurs a picture, for a background: it is shrunk far down and drawn large again.
func Soften(m *image.RGBA, w, h int) *image.RGBA {
	small := Shrink(m, max(w/40, 4), max(h/40, 4))
	mid := New(w/8, h/8)
	mid.Scale(small, mid.Rect, 0, 0, float32(small.Rect.Dx()), float32(small.Rect.Dy()))
	out := New(w, h)
	out.Scale(mid.RGBA, out.Rect, 0, 0, float32(mid.W()), float32(mid.H()))
	return out.RGBA
}

// Tint multiplies the canvas by a color, as warm light does at night.
func (c *Canvas) Tint(r image.Rectangle, fr, fg, fb float32) {
	r = r.Intersect(c.Clip)
	kr, kg, kb := uint32(fr*256), uint32(fg*256), uint32(fb*256)
	Each(r, func(a, b int) {
		for y := a; y < b; y++ {
			row := c.row(y)
			for x := r.Min.X; x < r.Max.X; x++ {
				v := row[x]
				row[x] = (v&0xff)*kr>>8 | (v>>8&0xff)*kg>>8<<8 | (v>>16&0xff)*kb>>8<<16 | 0xff000000
			}
		}
	})
}

// Grow draws a small picture k times as large, smoothly. It is quick: each row is widened once, and
// the rows between are mixed from two of those.
func (c *Canvas) Grow(m *image.RGBA, k int) {
	r := c.Clip
	Each(r, func(y0, y1 int) {
		w := c.Rect.Dx()
		a, b := make([]uint32, w), make([]uint32, w)
		have := -2
		widen := func(dst []uint32, y int) {
			y = min(y, m.Rect.Dy()-1)
			src := unsafe.Slice((*uint32)(unsafe.Pointer(&m.Pix[y*m.Stride])), m.Rect.Dx())
			for i, x := 0, 0; x < w; i++ {
				p, q := src[min(i, len(src)-1)], src[min(i+1, len(src)-1)]
				for j := 0; j < k && x < w; j++ {
					dst[x] = over(p, q, uint32(j*256/k))
					x++
				}
			}
		}
		for y := y0; y < y1; y++ {
			i, t := y/k, uint32(y%k*256/k)
			if i != have {
				if i == have+1 {
					a, b = b, a
				} else {
					widen(a, i)
				}
				widen(b, i+1)
				have = i
			}
			dst := c.row(y)
			for x := r.Min.X; x < r.Max.X; x++ {
				dst[x] = over(a[x], b[x], t)
			}
		}
	})
}
