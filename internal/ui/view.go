package ui

import (
	"hash/fnv"
	"image"

	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/paint"
)

// part is one thing on a view: where it is, words that change when it looks different, how it is drawn,
// and what a finger does to it.
type part struct {
	id   string
	r    image.Rectangle
	key  string
	draw func(c *paint.Canvas)

	tap   func()
	slide func(p hw.Phase, x, y float32) // it follows a finger that moves along it
	roll  bool                           // it belongs to what scrolls
}

// which is a number that a part keeps, for its sound.
func (p *part) which() int {
	h := fnv.New32a()
	h.Write([]byte(p.id))
	return int(h.Sum32() >> 1 % 9973)
}

// view is a full screen of parts over a backdrop. Only what changed is drawn again.
type view struct {
	back, out *paint.Canvas
	key       string
	parts     []part
	drawn     map[string]string
	at        map[string]image.Rectangle
	bare      bool
}

func (v *view) lose() { v.key, v.bare = "", true }

// show brings the view up to date and answers what changed.
func (v *view) show(w, h int, key string, backdrop func(*paint.Canvas), parts []part) []image.Rectangle {
	if v.out == nil || v.out.W() != w || v.out.H() != h {
		v.back, v.out = paint.New(w, h), paint.New(w, h)
		v.bare = true
	}
	all := v.bare || key != v.key || v.drawn == nil
	if all {
		v.key, v.bare = key, false
		backdrop(v.back)
		v.drawn, v.at = map[string]string{}, map[string]image.Rectangle{}
	}
	var dirty []image.Rectangle
	if all {
		dirty = []image.Rectangle{v.out.Rect}
	}
	seen := make(map[string]bool, len(parts))
	for _, p := range parts {
		seen[p.id] = true
		if is, was := v.drawn[p.id]; !was || is != p.key || v.at[p.id] != p.r {
			if !all {
				if was {
					dirty = join(dirty, v.at[p.id].Intersect(v.out.Rect))
				}
				dirty = join(dirty, p.r.Intersect(v.out.Rect))
			}
			v.drawn[p.id], v.at[p.id] = p.key, p.r
		}
	}
	for id := range v.drawn {
		if !seen[id] {
			dirty = join(dirty, v.at[id].Intersect(v.out.Rect))
			delete(v.drawn, id)
			delete(v.at, id)
		}
	}
	v.parts = parts
	for _, r := range dirty {
		on := v.out.In(r)
		on.Copy(v.back.RGBA, 0, 0)
		for _, p := range parts {
			if p.draw != nil && p.r.Overlaps(r) {
				p.draw(on.In(p.r))
			}
		}
	}
	return dirty
}

// hit finds the part under a finger, the top one first, with a little room around small ones.
func (v *view) hit(x, y int, u float32) *part {
	at := image.Pt(x, y)
	for _, grow := range []int{0, int(14 * u)} {
		for i := len(v.parts) - 1; i >= 0; i-- {
			if p := &v.parts[i]; (p.tap != nil || p.slide != nil) && at.In(p.r.Inset(-grow)) {
				return p
			}
		}
	}
	return nil
}

func join(to []image.Rectangle, r image.Rectangle) []image.Rectangle {
	if r.Empty() {
		return to
	}
	for i := 0; i < len(to); i++ {
		if to[i].Overlaps(r) {
			r = r.Union(to[i])
			to = append(to[:i], to[i+1:]...)
			i = -1
		}
	}
	return append(to, r)
}

// glide is a number on its way to another.
type glide struct{ v, to float64 }

// step moves it; it answers whether it is still going.
func (g *glide) step(dt, quick float64) bool {
	if g.v == g.to {
		return false
	}
	k := dt * quick
	if k > 1 {
		k = 1
	}
	g.v += (g.to - g.v) * k * (2 - k)
	if d := g.to - g.v; d < .0025 && d > -.0025 {
		g.v = g.to
	}
	return true
}

func (g *glide) set(v float64) { g.v, g.to = v, v }
