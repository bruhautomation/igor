// Package linux is OpenIgor's standard drivers: one for each kind of hardware the way Linux presents it.
// A device's profile says which to use and with what numbers. None of them knows a device's name.
package linux

import (
	"image"
	"runtime"
	"sync"
	"unsafe"

	"github.com/bruhautomation/openigor/internal/hw"
)

// page is one buffer of a panel, and what has changed since it was last painted.
type page struct {
	pix    []uint32
	stride int // in pixels
	stale  []image.Rectangle
	whole  bool
	turn   hw.Turn
}

func words32(b []byte) []uint32 { return unsafe.Slice((*uint32)(unsafe.Pointer(&b[0])), len(b)/4) }

func (p *page) spoil(rs []image.Rectangle, t hw.Turn) {
	if t != p.turn {
		p.turn, p.whole = t, true
	}
	if p.whole = p.whole || len(p.stale)+len(rs) > 48; p.whole {
		p.stale = p.stale[:0]
		return
	}
	p.stale = append(p.stale, rs...)
}

// tile is how much of the canvas is turned at once: small enough that what is read stays in the
// processor's cache, wide enough that the panel's memory is written in good runs.
const tile = 32

// paint brings the page up to date, on all processors at once. swap is for a panel that wants blue in
// the lowest byte.
func (p *page) paint(c *image.RGBA, panelW, panelH int, swap bool) {
	rs := p.stale
	if p.whole {
		rs = []image.Rectangle{c.Rect}
	}
	src, w := words32(c.Pix), c.Stride/4
	cw, ch := panelW, panelH
	if p.turn%180 != 0 {
		cw, ch = panelH, panelW
	}
	on := image.Rect(0, 0, cw, ch).Intersect(c.Rect)
	for _, r := range rs {
		r = r.Intersect(on)
		if r.Empty() {
			continue
		}
		each(r, func(r image.Rectangle) { p.part(src, w, r, panelW, panelH, swap) })
	}
	p.stale, p.whole = p.stale[:0], false
}

// each shares a rectangle out over the processors.
func each(r image.Rectangle, do func(image.Rectangle)) {
	n := min(runtime.NumCPU(), 4)
	if r.Dx()*r.Dy() < 40000 || n < 2 {
		do(r)
		return
	}
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		s := r
		s.Min.Y, s.Max.Y = r.Min.Y+r.Dy()*i/n, r.Min.Y+r.Dy()*(i+1)/n
		wg.Add(1)
		go func() { defer wg.Done(); do(s) }()
	}
	wg.Wait()
}

func (p *page) part(src []uint32, w int, r image.Rectangle, panelW, panelH int, swap bool) {
	switch p.turn {
	case 90, 270:
		if quickTurn && r.Dy() >= 16 && r.Dx() >= 4 {
			r = p.blocks(src, w, r, panelW, panelH, swap)
		}
		p.lines(src, w, r, panelW, panelH, swap)
	case 180:
		for y := r.Min.Y; y < r.Max.Y; y++ {
			at := (panelH - 1 - y) * p.stride
			line(p.pix[at+panelW-r.Max.X:at+panelW-r.Min.X], src, y*w+r.Max.X-1, -1, swap)
		}
	default:
		for y := r.Min.Y; y < r.Max.Y; y++ {
			line(p.pix[y*p.stride+r.Min.X:y*p.stride+r.Max.X], src, y*w+r.Min.X, 1, swap)
		}
	}
}

var asIs, blueFirst = [16]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}, [16]byte{2, 1, 0, 3, 6, 5, 4, 7, 10, 9, 8, 11, 14, 13, 12, 15}

// blocks does most of a rectangle 16 rows at a time, and returns the rows that are left.
func (p *page) blocks(src []uint32, w int, r image.Rectangle, panelW, panelH int, swap bool) image.Rectangle {
	order := &asIs
	if swap {
		order = &blueFirst
	}
	n := r.Dx() / 4
	rest := image.Rect(r.Min.X+4*n, r.Min.Y, r.Max.X, r.Max.Y)
	y := r.Min.Y
	for ; y+16 <= r.Max.Y; y += 16 {
		if p.turn == 90 {
			turnBlocks(&p.pix[r.Min.X*p.stride+panelW-y-16], 4*p.stride, &src[(y+15)*w+r.Min.X], -4*w, n, order)
		} else {
			turnBlocks(&p.pix[(panelH-1-r.Min.X)*p.stride+y], -4*p.stride, &src[y*w+r.Min.X], 4*w, n, order)
		}
	}
	if !rest.Empty() {
		p.lines(src, w, image.Rect(rest.Min.X, r.Min.Y, rest.Max.X, y), panelW, panelH, swap)
	}
	r.Min.Y = y
	return r
}

// lines turns a rectangle pixel by pixel.
func (p *page) lines(src []uint32, w int, r image.Rectangle, panelW, panelH int, swap bool) {
	for ty := r.Min.Y; ty < r.Max.Y; ty += tile {
		by := min(ty+tile, r.Max.Y)
		for x := r.Min.X; x < r.Max.X; x++ {
			if p.turn == 90 { // panel (panelW-1-y, x) shows canvas (x, y)
				row := p.pix[x*p.stride:]
				line(row[panelW-by:panelW-ty], src, (by-1)*w+x, -w, swap)
			} else {
				row := p.pix[(panelH-1-x)*p.stride:]
				line(row[ty:by], src, ty*w+x, w, swap)
			}
		}
	}
}

func line(dst, src []uint32, at, by int, swap bool) {
	if !swap {
		for i := range dst {
			dst[i] = src[at]
			at += by
		}
		return
	}
	for i := range dst {
		v := src[at]
		dst[i] = v&0xff00ff00 | v>>16&0xff | v&0xff<<16
		at += by
	}
}
