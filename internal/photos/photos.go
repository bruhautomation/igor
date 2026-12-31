// Package photos keeps the next photos ready for the screensaver, and the last ones: found, fetched, turned upright and
// made to fit, so that showing it costs nothing.
package photos

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	_ "image/png" // the other kind it reads
	"log/slog"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/bruhautomation/openigor/internal/paint"
	"github.com/bruhautomation/openigor/internal/settings"
)

// Ready is a photo that fits a screen of one size.
type Ready struct {
	Image *image.RGBA
	Whole bool
	ids   []string // the files it was made of, to make it again
	small []byte   // itself as a file, which is much quicker
}

// Album finds and prepares photos.
type Album struct {
	Set   *settings.Store
	List  func(ctx context.Context, folder string) ([]string, error)
	Fetch func(ctx context.Context, id string) ([]byte, error)

	mu    sync.Mutex
	w, h  int
	rest  time.Time // until then the processor is left alone
	asked time.Time
	wake  chan struct{}
	count int

	ids   []string
	order []int
	from  string
	at    time.Time
	over  []string           // passed over while looking for one of another shape: their turn comes next
	shape map[string]float64 // how wide each is for its height, as far as known

	// The photos in the order they are shown: up to place they were, and the others are ready to be. steps is how many
	// somebody turned on, or back, since the one at place came.
	trail  []*Ready
	place  int
	steps  int
	turned bool
	like   string // the settings they were made with
}

const (
	behind = 40 // photos that can be turned back to
	before = 2  // of those, how many wait as pictures
	ahead  = 3  // the same for those to come, while somebody looks
)

type loaded struct {
	*image.RGBA
	id string
}

// fits has everything made anew when the screen or the settings are others than before. It has a.mu.
func (a *Album) fits(w, h int) {
	like := ""
	for _, k := range []string{"photos.from", "photos.order", "photos.only", "photos.pair", "photos.fit", "photos.move"} {
		like += fmt.Sprint(a.Set.Get(k), "\n")
	}
	if a.w == w && a.h == h && a.like == like {
		return
	}
	a.w, a.h, a.like = w, h, like
	a.trail = a.trail[:min(a.place+1, len(a.trail))]
	a.steps = min(a.steps, 1)
	for _, r := range a.trail {
		r.Image, r.small = nil, nil
	}
}

// goal is the place of what is shown next.
func (a *Album) goal() int {
	if !a.turned {
		return a.place + 1
	}
	return a.place + a.steps
}

func (a *Album) ready(n int) bool {
	return n >= 0 && n < len(a.trail) && a.trail[n].Image != nil
}

func (a *Album) stir() {
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

// Warm has a photo made for a screen this large before anybody asks for it, and says whether it is ready.
func (a *Album) Warm(w, h int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.fits(w, h); a.ready(a.goal()) {
		return true
	}
	a.stir()
	return false
}

// Turn has the photo after be the next one, or the one before. Every time counts, also while the last one is still on
// its way. It says whether there is one.
func (a *Album) Turn(back bool) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	to := a.steps + 1
	if back {
		to = a.steps - 1
	}
	if a.place+to < 0 || a.place+to > len(a.trail) { // no further than one that has yet to be found
		return false
	}
	a.steps, a.turned = to, true
	a.stir()
	return true
}

// Next is the photo that is to be shown now, for a screen this large, or nil while it is not ready. Asking for one also
// has those around it made.
func (a *Album) Next(w, h int) *Ready {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.fits(w, h)
	a.asked = time.Now()
	defer a.stir()
	n := a.goal()
	if !a.ready(n) {
		return nil
	}
	r := *a.trail[n]
	a.rest = a.asked.Add(2500 * time.Millisecond) // it is about to be faded in
	if a.turned {
		a.rest = a.asked.Add(500 * time.Millisecond)
	}
	a.place, a.steps, a.turned = n, 0, false
	if over := a.place - behind; over > 0 {
		a.trail, a.place = slices.Delete(a.trail, 0, over), behind
	}
	for i, t := range a.trail {
		if i < a.place-before || i > a.place+ahead {
			t.Image = nil
		}
	}
	return &r
}

// Count is how many photos there are.
func (a *Album) Count() int { a.mu.Lock(); defer a.mu.Unlock(); return a.count }

// Setup makes it ready to run.
func (a *Album) Setup() { a.wake, a.place = make(chan struct{}, 1), -1 }

// lacks is the place of the photo to make next, and whether somebody waits for it. The one that is shown next comes
// first, then those that somebody may turn to.
func (a *Album) lacks() (n int, now, any bool) {
	if n = a.goal(); !a.ready(n) {
		return min(n, len(a.trail)), a.turned, true
	}
	if time.Since(a.asked) > time.Minute { // nobody looks
		return 0, false, false
	}
	for _, by := range []int{1, -1, 2, 3, -2} {
		if n = a.place + by; n >= 0 && n <= len(a.trail) && !a.ready(n) {
			return n, false, true
		}
	}
	return 0, false, false
}

// Run prepares photos while somebody asks for them.
func (a *Album) Run(ctx context.Context) {
	wait := func(d time.Duration, wakes bool) {
		wake := a.wake
		if !wakes {
			wake = nil
		}
		select {
		case <-ctx.Done():
		case <-time.After(d):
		case <-wake:
		}
	}
	for ctx.Err() == nil {
		a.mu.Lock()
		w, h, like := a.w, a.h, a.like
		n, now, any := a.lacks()
		rest := time.Until(a.rest)
		var again *Ready
		if any = any && w > 0; any && n < len(a.trail) {
			again = a.trail[n]
		}
		a.mu.Unlock()
		if !any {
			wait(time.Hour, true)
			continue
		}
		if rest > 0 && !now {
			wait(rest, true)
			continue
		}
		if again != nil {
			r := again.open()
			if r == nil {
				if r = a.remake(ctx, w, h, again.ids); r != nil {
					r.keep()
				}
			}
			a.mu.Lock()
			switch i := slices.Index(a.trail, again); {
			case i < 0 || a.w != w || a.h != h || a.like != like:
			case r != nil:
				again.Image, again.Whole, again.small = r.Image, r.Whole, r.small
			default: // it is gone from the folder
				a.trail = slices.Delete(a.trail, i, i+1)
				if i <= a.place {
					a.place--
				}
				if a.place+a.steps < 0 {
					a.steps, a.turned = 0, false
				}
			}
			a.mu.Unlock()
			continue
		}
		r := a.make(ctx, w, h)
		if r == nil {
			wait(5*time.Second, false)
			continue
		}
		r.keep()
		a.mu.Lock()
		if a.w == w && a.h == h && a.like == like {
			a.trail = append(a.trail, r)
		}
		a.mu.Unlock()
	}
}

// keep puts it away as a file: some hundred kilobytes, where the picture has several million.
func (r *Ready) keep() {
	var b bytes.Buffer
	if jpeg.Encode(&b, r.Image, &jpeg.Options{Quality: 93}) == nil {
		r.small = b.Bytes()
	}
}

// open is the picture again, or nil.
func (r *Ready) open() *Ready {
	if r.small == nil {
		return nil
	}
	m, err := jpeg.Decode(bytes.NewReader(r.small))
	if err != nil {
		return nil
	}
	p := image.NewRGBA(m.Bounds())
	draw.Draw(p, p.Rect, m, image.Point{}, draw.Src)
	return &Ready{Image: p, Whole: r.Whole, ids: r.ids, small: r.small}
}

func (a *Album) pick(ctx context.Context) string {
	from := a.Set.Str("photos.from") + "\n" + a.Set.Str("photos.order")
	if from != a.from || time.Since(a.at) > 30*time.Minute || len(a.ids) == 0 {
		ids, err := a.List(ctx, a.Set.Str("photos.from"))
		if err != nil {
			slog.Warn("No list of photos", "err", err)
			if len(a.ids) == 0 {
				return ""
			}
		} else if !slices.Equal(ids, a.ids) || from != a.from {
			a.ids, a.order, a.over = ids, nil, nil
			slog.Info("Photos", "count", len(ids))
		}
		a.from, a.at = from, time.Now()
		a.mu.Lock()
		a.count = len(a.ids)
		a.mu.Unlock()
	}
	if len(a.ids) == 0 {
		return ""
	}
	if len(a.order) == 0 {
		if a.Set.Str("photos.order") == "name" {
			for i := range a.ids {
				a.order = append(a.order, i)
			}
		} else {
			a.order = rand.Perm(len(a.ids))
		}
	}
	id := a.ids[a.order[0]]
	a.order = a.order[1:]
	return id
}

// wanted says whether photos of this shape are to be shown on such a screen. A square one always is.
func (a *Album) wanted(shape float64, w, h int) bool {
	only := a.Set.Str("photos.only")
	if only == "match" {
		only = "landscape"
		if h > w {
			only = "portrait"
		}
	}
	return only != "landscape" && only != "portrait" || shape > .95 && shape < 1.05 || (shape > 1) == (only == "landscape")
}

// load is the next photo to show on such a screen. With like it is the next that also has such a shape,
// among the few that follow: those passed over come right after.
func (a *Album) load(ctx context.Context, w, h int, like func(shape float64) bool) *loaded {
	if a.shape == nil {
		a.shape = map[string]float64{}
	}
	var over []string
	defer func() { a.over = append(over, a.over...) }()
	take := func(id string) (m *loaded, seen bool) {
		s, known := a.shape[id]
		if known && !a.wanted(s, w, h) {
			return nil, false
		}
		if !known || like == nil || like(s) {
			b, err := a.Fetch(ctx, id)
			if err == nil && !known {
				if s, err = shape(b); err == nil {
					a.shape[id] = s
				}
			}
			if err == nil && !a.wanted(s, w, h) {
				return nil, true
			}
			if err == nil && (like == nil || like(s)) {
				var p *image.RGBA
				if p, err = Decode(b, max(w, h)*5/4); err == nil {
					return &loaded{p, id}, true
				}
			}
			if err != nil {
				slog.Warn("A photo was passed over", "err", err)
				return nil, true
			}
		}
		over = append(over, id)
		return nil, true
	}
	for len(a.over) > 0 {
		id := a.over[0]
		a.over = a.over[1:]
		if m, _ := take(id); m != nil {
			return m
		}
	}
	// The rest of a round is left for later: every photo of a new shape has to be fetched to know it.
	looks := 40
	if like != nil {
		looks = 8
		if a.Set.Str("photos.order") == "name" {
			looks = 1
		}
		looks -= len(over)
	}
	for n := 0; looks > 0 && n <= 2*len(a.ids) && ctx.Err() == nil; n++ {
		id := a.pick(ctx)
		if id == "" {
			return nil
		}
		if slices.Contains(over, id) {
			continue
		}
		m, seen := take(id)
		if m != nil {
			return m
		}
		if seen {
			looks--
		}
	}
	return nil
}

func (a *Album) make(ctx context.Context, w, h int) *Ready {
	m := a.load(ctx, w, h, nil)
	if m == nil {
		return nil
	}
	pic := m.RGBA
	hw, hh := w/2, h // what each of two gets
	if h > w {
		hw, hh = w, h/2
	}
	own, half := float64(w)/float64(h), float64(hw)/float64(hh)
	fits := func(s float64) bool { return lost(s, half) < .4 }
	s := float64(pic.Rect.Dx()) / float64(pic.Rect.Dy())
	switch pair := a.Set.Str("photos.pair"); {
	case pair == "always":
		fits = nil
	case pair == "auto" && a.Set.Str("photos.fit") == "smart" && lost(s, own) > .3 && fits(s):
	default:
		r := a.one(w, h, pic)
		r.ids = []string{m.id}
		return r
	}
	// Two that are narrow for the screen go side by side, or above each other on an upright one.
	if o := a.load(ctx, w, h, fits); o != nil && o.id != m.id {
		return &Ready{Image: two(w, h, pic, o.RGBA), Whole: true, ids: []string{m.id, o.id}}
	}
	r := a.one(w, h, pic)
	r.ids = []string{m.id}
	return r
}

// remake makes one that was shown before.
func (a *Album) remake(ctx context.Context, w, h int, ids []string) *Ready {
	var all []*image.RGBA
	for _, id := range ids {
		b, err := a.Fetch(ctx, id)
		if err != nil {
			return nil
		}
		m, err := Decode(b, max(w, h)*5/4)
		if err != nil {
			return nil
		}
		all = append(all, m)
	}
	switch len(all) {
	case 1:
		return a.one(w, h, all[0])
	case 2:
		return &Ready{Image: two(w, h, all[0], all[1]), Whole: true}
	}
	return nil
}

// two puts them side by side, or above each other on an upright screen.
func two(w, h int, m, o *image.RGBA) *image.RGBA {
	gap := max(w, h) / 160
	c := paint.New(w, h)
	if w >= h {
		fill(c, m, image.Rect(0, 0, w/2-gap/2, h))
		fill(c, o, image.Rect(w/2+gap/2, 0, w, h))
	} else {
		fill(c, m, image.Rect(0, 0, w, h/2-gap/2))
		fill(c, o, image.Rect(0, h/2+gap/2, w, h))
	}
	return c.RGBA
}

// one has the screen to itself.
func (a *Album) one(w, h int, m *image.RGBA) *Ready {
	how := a.Set.Str("photos.fit")
	if how == "fill" || how == "smart" && loss(m, w, h) <= .3 {
		if a.Set.Is("photos.move") { // some more than the screen, to move over
			k := max(float32(w)/float32(m.Rect.Dx()), float32(h)/float32(m.Rect.Dy())) * 1.06
			return &Ready{Image: paint.Shrink(m, max(int(float32(m.Rect.Dx())*k), w), max(int(float32(m.Rect.Dy())*k), h))}
		}
		c := paint.New(w, h)
		fill(c, m, c.Rect)
		return &Ready{Image: c.RGBA}
	}
	// All of it, over a blur of itself.
	c := paint.New(w, h)
	c.Copy(paint.Soften(m, w, h), 0, 0)
	c.Fill(c.Rect, paint.Hex(0).At(.35))
	k := min(float32(w)/float32(m.Rect.Dx()), float32(h)/float32(m.Rect.Dy()))
	s := paint.Shrink(m, max(int(float32(m.Rect.Dx())*k), 1), max(int(float32(m.Rect.Dy())*k), 1))
	c.Copy(s, (w-s.Rect.Dx())/2, (h-s.Rect.Dy())/2)
	return &Ready{Image: c.RGBA, Whole: true}
}

// loss is the share of a photo that is cut off when it fills a box.
func loss(m *image.RGBA, w, h int) float64 {
	return lost(float64(m.Rect.Dx())/float64(m.Rect.Dy()), float64(w)/float64(h))
}

// lost is that for two shapes, each the width for a height of one.
func lost(a, b float64) float64 { return 1 - min(a/b, b/a) }

// shape is how wide a photo is for its height, the right way up. Only the file's beginning is read.
func shape(b []byte) (float64, error) {
	c, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return 0, err
	}
	if c.Width < 1 || c.Height < 1 {
		return 0, image.ErrFormat
	}
	if turned(b) >= 5 {
		c.Width, c.Height = c.Height, c.Width
	}
	return float64(c.Width) / float64(c.Height), nil
}

// fill covers a box. What is cut off comes off the bottom rather than the top, where the heads are.
func fill(c *paint.Canvas, m *image.RGBA, r image.Rectangle) {
	k := max(float32(r.Dx())/float32(m.Rect.Dx()), float32(r.Dy())/float32(m.Rect.Dy()))
	s := paint.Shrink(m, max(int(float32(m.Rect.Dx())*k+.5), r.Dx()), max(int(float32(m.Rect.Dy())*k+.5), r.Dy()))
	c.In(r).Copy(s, r.Min.X-(s.Rect.Dx()-r.Dx())/2, r.Min.Y-(s.Rect.Dy()-r.Dy())*2/5)
}

// Decode reads a photo, no larger than most either way, the right way up.
func Decode(b []byte, most int) (*image.RGBA, error) {
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	r := src.Bounds()
	w, h := r.Dx(), r.Dy()
	var m *image.RGBA
	// Large photos are read at every second or third dot of the nearest smaller size first: a whole one
	// can be 50 MB.
	if k := max(w, h) / (most * 2); k > 1 {
		m = image.NewRGBA(image.Rect(0, 0, w/k, h/k))
		paint.Each(m.Rect, func(y0, y1 int) {
			for y := y0; y < y1; y++ {
				for x := range w / k {
					// four dots of each, so that fine patterns do not turn to noise
					var sum [3]uint32
					for i := range 4 {
						cr, cg, cb, _ := src.At(r.Min.X+x*k+i%2*k/2, r.Min.Y+y*k+i/2*k/2).RGBA()
						sum[0], sum[1], sum[2] = sum[0]+cr, sum[1]+cg, sum[2]+cb
					}
					p := m.Pix[y*m.Stride+x*4:]
					p[0], p[1], p[2], p[3] = uint8(sum[0]>>10), uint8(sum[1]>>10), uint8(sum[2]>>10), 255
				}
			}
		})
	} else {
		m = image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(m, m.Rect, src, r.Min, draw.Src)
	}
	src = nil
	if w, h = m.Rect.Dx(), m.Rect.Dy(); max(w, h) > most {
		m = paint.Shrink(m, w*most/max(w, h), h*most/max(w, h))
	}
	return upright(m, turned(b)), nil
}

// turned is how a camera says it was held, from a JPEG's Exif part: 1 to 8, as that has it.
func turned(b []byte) int {
	if len(b) < 4 || b[0] != 0xff || b[1] != 0xd8 {
		return 1
	}
	for i := 2; i+4 < len(b) && b[i] == 0xff; {
		n := int(binary.BigEndian.Uint16(b[i+2:]))
		if b[i+1] == 0xda || n < 2 || i+2+n > len(b) {
			break
		}
		if e := b[i+4 : i+2+n]; b[i+1] == 0xe1 && len(e) > 14 && string(e[:6]) == "Exif\x00\x00" {
			e = e[6:]
			var o binary.ByteOrder = binary.BigEndian
			if e[0] == 'I' {
				o = binary.LittleEndian
			}
			at := int(o.Uint32(e[4:]))
			if at < 0 || at+2 > len(e) {
				return 1
			}
			for k := range int(o.Uint16(e[at:])) {
				p := at + 2 + 12*k
				if p+12 > len(e) {
					return 1
				}
				if o.Uint16(e[p:]) == 0x112 {
					if v := int(o.Uint16(e[p+8:])); v >= 1 && v <= 8 {
						return v
					}
				}
			}
			return 1
		}
		i += 2 + n
	}
	return 1
}

func upright(m *image.RGBA, how int) *image.RGBA {
	if how <= 1 {
		return m
	}
	w, h := m.Rect.Dx(), m.Rect.Dy()
	ow, oh := w, h
	if how >= 5 {
		ow, oh = h, w
	}
	out := image.NewRGBA(image.Rect(0, 0, ow, oh))
	paint.Each(out.Rect, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			for x := range ow {
				var sx, sy int
				switch how {
				case 2:
					sx, sy = w-1-x, y
				case 3:
					sx, sy = w-1-x, h-1-y
				case 4:
					sx, sy = x, h-1-y
				case 5:
					sx, sy = y, x
				case 6:
					sx, sy = y, h-1-x
				case 7:
					sx, sy = w-1-y, h-1-x
				case 8:
					sx, sy = w-1-y, x
				}
				copy(out.Pix[y*out.Stride+x*4:][:4], m.Pix[sy*m.Stride+sx*4:][:4])
			}
		}
	})
	return out
}
