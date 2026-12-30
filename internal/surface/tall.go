package surface

import "math"

// A page may have another for a tablet stood on end: the page named as it is with " tall" after it. It is
// written in the same units as the rest, stretched with the glass.

const (
	tallFoot = 632. // where a page with tabs ends, in the file
	tallTabs = 712. // where the tabs begin on a tall glass: they need no more height there than on a wide one
)

func (s *Surface) upright(r Room) Room {
	if s.Canvas.Rect.Dy() <= s.Canvas.Rect.Dx() {
		return r
	}
	at := map[string]int{}
	for i, p := range r.Pages {
		at[p.Name] = i
	}
	pages := append([]Page(nil), r.Pages...)
	for i, p := range r.Pages {
		n, ok := at[p.Name+" tall"]
		if !ok {
			continue
		}
		tabs := false
		for _, e := range r.Pages[n].Parts {
			tabs = tabs || e.Kind == "tab"
		}
		parts := append([]Elem(nil), r.Pages[n].Parts...)
		split(parts)
		if tabs {
			for k := range parts {
				parts[k] = stretched(parts[k])
			}
		}
		pages[i].Tall, pages[i].Parts = true, parts
	}
	r.Pages = pages
	return r
}

// split puts a chart under the thermostats where a page has both at one place: each needs more height in
// the file than half a page of it, and has it on a tall glass.
func split(parts []Elem) {
	t, c := -1, -1
	for i, e := range parts {
		switch e.Kind {
		case "thermostats":
			t = i
		case "chart":
			c = i
		}
	}
	if t < 0 || c < 0 || parts[t].At != parts[c].At {
		return
	}
	y, h := parts[t].At[1].a, parts[t].At[3].a
	parts[t].At[3] = num(h * .44)
	parts[c].At[1], parts[c].At[3] = num(y+h*.46), num(h*.54)
}

func stretched(e Elem) Elem {
	y, h := e.At[1].a, e.At[3].a
	switch {
	case e.Kind == "tab":
		e.At[1], e.At[3] = num(tallTabs+6), num(60)
	case y > tallFoot && h < 10: // the line over the tabs
		e.At[1], e.At[3] = num(tallTabs-3), num(2)
	case y > tallFoot:
	default:
		k := (tallTabs - 14) / tallFoot
		scale := func(n Num) Num { return Num{n.a * k, n.b * k, n.live} }
		e.At[1], e.At[3] = scale(e.At[1]), scale(e.At[3])
	}
	return e
}

// camerasUpright is one large picture over two columns of small ones.
func (l *look) camerasUpright(e Elem, b box, whole func(box) box) (big box, small []box) {
	gap, n := 14*l.u, len(e.List)
	big = whole(box{b.x, b.y, b.w, b.w * 9 / 16})
	if n < 2 {
		return big, nil
	}
	top := big.y + big.h + gap
	rows := (n + 1) / 2
	w := (b.w - gap) / 2
	h := min(w*9/16, (b.y+b.h-top-gap*float64(rows-1))/float64(rows))
	for i := range n {
		small = append(small, whole(box{b.x + float64(i%2)*(w+gap), top + math.Floor(float64(i)/2)*(h+gap), w, h}))
	}
	return big, small
}
