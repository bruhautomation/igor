package ui

import (
	"fmt"
	"hash/fnv"
	"image"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/bruhautomation/igor/internal/face"
	"github.com/bruhautomation/igor/internal/paint"
	"github.com/bruhautomation/igor/internal/photos"
	"github.com/bruhautomation/igor/internal/settings"
)

// Home screens, screensavers and themes are chosen by how they look: each is a small picture of this very screen with
// this device's own settings, so a part that is off is not in it. They are drawn aside, one at a time.

// shot is one that was drawn.
type shot struct {
	m  *image.RGBA
	of string // what it was drawn with: another one is wanted when that is different
}

type pictures struct {
	are  map[string]shot
	want []asked
	busy bool
	of   string // what they are to be drawn with now
}

type asked struct{ id, key, value string }

// shows is what of the screen a setting chooses, or "" when it has no picture.
func shows(d settings.Def) string {
	switch {
	case d.Kind != settings.Choice:
	case d.Mine == "home", d.Mine == "theme":
		return "home"
	case d.Mine == "screensaver":
		if d.Group == "night" {
			return "nightsaver"
		}
		return "saver"
	}
	return ""
}

// drawnWith is everything that changes how the pictures look.
func (s *Shell) drawnWith() string {
	h := fnv.New64a()
	for _, d := range s.Set.Defs() {
		switch d.Key {
		case "home.style", "saver.kind", "night.saver": // each picture has its own
			continue
		}
		if slices.Contains([]string{"home", "display", "screensaver", "night", "calendar"}, d.Group) || strings.HasPrefix(d.Key, "clock.") {
			fmt.Fprint(h, d.Key, s.Set.Get(d.Key), "|")
		}
	}
	own := s.Own.All()
	for _, id := range slices.Sorted(maps.Keys(own)) {
		fmt.Fprint(h, id, own[id].Version, "|")
	}
	return fmt.Sprint(h.Sum64(), s.w, s.h)
}

// picture is the one of a choice, once it is there. It asks for it when it is not, or no longer right.
func (s *Shell) picture(d settings.Def, value string) *image.RGBA {
	id := d.Key + "=" + value
	is := s.pics.are[id]
	if is.of != s.pics.of && !slices.ContainsFunc(s.pics.want, func(w asked) bool { return w.id == id }) {
		s.pics.want = append(s.pics.want, asked{id, d.Key, value})
	}
	return is.m
}

// draws has the next of them drawn.
func (s *Shell) draws() {
	if s.setting.to != 1 {
		s.pics.want = nil
	}
	if s.pics.busy || len(s.pics.want) == 0 {
		return
	}
	w := s.pics.want[0]
	s.pics.want, s.pics.busy = s.pics.want[1:], true
	with := map[string]any{}
	show := ""
	for _, d := range s.Set.Defs() {
		with[d.Key] = s.Set.Get(d.Key)
		if d.Key == w.key {
			show = shows(d)
		}
	}
	with[w.key] = w.value
	switch w.key {
	case "saver.kind":
		with["saver.on"] = true
	case "look.theme": // on the home screen with the most of them: one's own may have its own colors
		with["home.style"] = "all"
	}
	of, own, sw, sh := s.pics.of, s.Own, s.w, s.h
	go func() {
		m := miniature(own, with, show, w.value, sw, sh)
		s.Post(func(s *Shell) {
			if s.pics.are == nil {
				s.pics.are = map[string]shot{}
			}
			s.pics.are[w.id], s.pics.busy = shot{m, of}, false
		})
	}()
}

// miniature draws it: twice as large as it will be shown at most, which is enough for a screen's thinnest lines.
func miniature(own *face.Shelf, with map[string]any, show, value string, w, h int) *image.RGBA {
	by := float64(min(w, h)) / 300
	if by > 1 {
		w, h = int(float64(w)/by), int(float64(h)/by)
	}
	if value == "dark" {
		return paint.New(w, h).RGBA
	}
	now := time.Now()
	now = time.Date(now.Year(), now.Month(), now.Day(), 10, 8, 24, 0, now.Location())
	p := NewPreviewOf(own, settings.Memory(with), show, w, h, now, nil, nil, func(w, h int) *Photo {
		m, err := photos.Decode(photos.Painted(0), 960)
		if err != nil {
			return nil
		}
		return &Photo{Image: photos.Filling(m, w, h)}
	})
	m := p.Frame(now)
	for i := range 8 { // what fades in is there then
		m = p.Frame(now.Add(time.Duration(i+1) * 500 * time.Millisecond))
	}
	return m
}

// pictureRow is a choice by pictures: the one that is used, and behind a touch all there are. It answers how high it is.
func (s *Shell) pictureRow(d settings.Def, x, y, w float32, row func(part, float32)) float32 {
	k, u, id, is := s.look, s.u, d.Key, s.Set.Str(d.Key)
	wide := float32(s.w) / float32(s.h)
	now := is
	for _, o := range d.Options {
		if o.Value == is {
			now = o.Name
		}
	}
	frame := func(c *paint.Canvas, value string, x, y, tw, th float32, on bool) {
		if on {
			c.Round(x-5*u, y-5*u, tw+10*u, th+10*u, 17*u, k.accent)
		}
		if m := s.picture(d, value); m != nil {
			c.Scale(m, image.Rect(int(x), int(y), int(x+tw), int(y+th)), 0, 0, float32(m.Rect.Dx()), float32(m.Rect.Dy()))
			c.Edge(x, y, tw, th, 4*u, 2*u, k.text.At(.14))
			return
		}
		c.Fill(image.Rect(int(x), int(y), int(x+tw), int(y+th)), k.low)
		c.Icon("image", x+tw/2, y+th/2, 40*u, k.dim)
	}
	fresh := func(value string) string { // it is drawn again when its picture came, or is no longer right
		at := s.pics.are[id+"="+value]
		return fmt.Sprint(at.of, at.of == s.pics.of)
	}
	open := s.unfold == id

	// what is used now
	th := 128 * u
	tw := th * wide
	if wide < 1 {
		th = 190 * u
		tw = th * wide
	}
	h0 := th + 40*u
	tx := x + 24*u + tw + 28*u
	head := h0
	if open {
		tx = x + 24*u
		if head = 76 * u; d.Help != "" {
			head = 96 * u
		}
	}
	line := y + head/2 - 18*u // where its name is
	if open && d.Help == "" {
		line = y + head/2
	}
	icon := "down"
	room := x + w - 72*u - tx
	total := head

	// all there are, in two lots: what comes with Igor and what was added
	type cell struct {
		o    settings.Option
		x, y float32
	}
	var cells []cell
	type title struct {
		say string
		y   float32
	}
	var titles []title
	var cw, ch float32
	if open {
		icon = "up"
		most := 236 * u
		if wide < 1 {
			most = 200 * u
		}
		n := max(int((w-48*u+18*u)/(most+18*u)+.6), 2)
		cw = (w - 48*u - 18*u*float32(n-1)) / float32(n)
		ch = cw / wide
		cy := y + head + 6*u
		own := func(o settings.Option) bool { return settings.OwnFace(o.Value) }
		for _, lot := range []struct {
			say string
			own bool
		}{{"Yours and from the gallery", true}, {"Comes with Igor", false}} {
			i := 0
			for _, o := range d.Options {
				if own(o) != lot.own {
					continue
				}
				if i == 0 {
					titles = append(titles, title{lot.say, cy + 14*u})
					cy += 42 * u
				} else if i%n == 0 {
					cy += ch + 56*u
				}
				cells = append(cells, cell{o, x + 24*u + float32(i%n)*(cw+18*u), cy})
				i++
			}
			if i > 0 {
				cy += ch + 66*u
			}
		}
		titles = append(titles, title{"For more, or to change one: the Library in Igor Hub", cy + 2*u})
		total = cy + 30*u - y
	}
	row(part{id: id, r: s.box(x, y, w, total), key: fmt.Sprint(y, total, open, now, s.lit(id), fresh(is)), tap: func() {
		if s.unfold = id; open {
			s.unfold = ""
		}
	}, draw: func(c *paint.Canvas) {
		c.Round(x, y, w, total, 26*u, s.press_(k.card, id))
		mid := line + 18*u
		if !open {
			frame(c, is, x+24*u, y+20*u, tw, th, false)
		}
		c.Text(plain, 28*u, paint.Fit(plain, 28*u, d.Name, room-tipW*u), tx, line, 0, k.text)
		if open {
			c.Text(plain, 21*u, paint.Fit(plain, 21*u, d.Help, room), tx, mid+20*u, 0, k.dim)
		} else {
			c.Text(bold, 25*u, paint.Fit(bold, 25*u, now, room), tx, mid+18*u, 0, k.accent)
		}
		c.Icon(icon, x+w-40*u, y+head/2, 26*u, k.dim)
		for _, t := range titles {
			c.Text(plain, 21*u, paint.Fit(plain, 21*u, t.say, w-48*u), x+24*u, t.y, 0, k.dim)
		}
	}}, 0)
	s.info(d, tx+paint.Width(plain, 28*u, paint.Fit(plain, 28*u, d.Name, room-tipW*u)), line, nil, row)
	for _, p := range cells {
		on, cid := p.o.Value == is, id+"="+p.o.Value
		row(part{id: cid, r: s.box(p.x-6*u, p.y-6*u, cw+12*u, ch+48*u), key: fmt.Sprint(on, p.x, p.y, s.lit(cid), fresh(p.o.Value)), tap: func() {
			_ = s.Set.Set(id, p.o.Value)
		}, draw: func(c *paint.Canvas) {
			frame(c, p.o.Value, p.x, p.y, cw, ch, on || s.pressed == cid)
			face, col := plain, k.text
			if on {
				face, col = bold, k.accent
			}
			c.Text(face, 23*u, paint.Fit(face, 23*u, p.o.Name, cw+12*u), p.x+cw/2, p.y+ch+24*u, .5, col)
		}}, 0)
	}
	return total
}
