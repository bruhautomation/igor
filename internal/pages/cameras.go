package pages

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	_ "image/png"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// Pictures for a screen that shows them: a home's cameras, and what a player plays. A screen says which it
// looks at and how large. Home Assistant is asked for one at a time, it is cut to size here, and the next
// one is asked for when the screen has drawn the last. They are kept nowhere, and nobody looking means
// none is asked for.

const (
	largeGap = 350 * time.Millisecond // the least time between two pictures of one
	smallGap = 10 * time.Second
	slowest  = 5 * time.Second // to draw one, before the next is sent all the same
	mostRaw  = 12 << 20
	mostDots = 40_000_000
)

// fitted is a picture cut and made to w by h.
func fitted(raw []byte, w, h, quality int) ([]byte, error) {
	c, kind, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	if c.Width < 1 || c.Height < 1 || c.Width*c.Height > mostDots {
		return nil, errors.New("that is no picture to show")
	}
	if kind == "jpeg" && c.Width == w && c.Height == h {
		return raw, nil
	}
	m, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	from := m.Bounds()
	if cut := c.Height * w / h; cut < c.Width {
		from.Min.X += (c.Width - cut) / 2
		from.Max.X = from.Min.X + max(cut, 1)
	} else if cut := c.Width * h / w; cut < c.Height {
		from.Min.Y += (c.Height - cut) / 2
		from.Max.Y = from.Min.Y + max(cut, 1)
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.BiLinear.Scale(out, out.Rect, m, from, draw.Src, nil)
	var b bytes.Buffer
	err = jpeg.Encode(&b, out, &jpeg.Options{Quality: quality})
	return b.Bytes(), err
}

// picture asks for one of a camera, or of what plays on a player.
func (l *Live) picture(ctx context.Context, id string, w, h, quality int) ([]byte, error) {
	ctx, done := context.WithTimeout(ctx, 10*time.Second)
	defer done()
	path := "/camera_proxy/" + id
	if domain(id) == "media_player" {
		path = "/media_player_proxy/" + id
	}
	raw, err := l.get(ctx, path, mostRaw)
	if err != nil {
		return nil, err
	}
	return fitted(raw, w, h, quality)
}

type size struct {
	w, h  int
	large bool
}

// watch is what one screen looks at. Its two loops, one for the large picture so that it never waits for
// the small ones, live as long as the screen's connection.
type watch struct {
	l     *Live
	send  func([]byte) error
	nudge [2]chan struct{}

	mu    sync.Mutex
	want  map[string]size
	sent  map[string]time.Time
	arts  map[string]string // what the screen knows to play on each player, by surface.Media's Art
	drawn map[string]string // and of which of those it has the picture
	waits time.Time         // since when the screen draws the last large one
}

func newWatch(ctx context.Context, l *Live, send func([]byte) error) *watch {
	w := &watch{l: l, send: send, nudge: [2]chan struct{}{make(chan struct{}, 1), make(chan struct{}, 1)},
		want: map[string]size{}, sent: map[string]time.Time{}, drawn: map[string]string{}}
	go w.each(ctx, false)
	go w.each(ctx, true)
	return w
}

func (w *watch) poke() {
	for _, c := range w.nudge {
		select {
		case c <- struct{}{}:
		default:
		}
	}
}

// look sets what is looked at: {"camera.x": [w, h, 0], "camera.x+": [w, h, 1]}, where + is the large one.
func (w *watch) look(asked map[string][]int, allowed func(id string) bool) {
	want := map[string]size{}
	for name, s := range asked {
		id, large := strings.CutSuffix(name, "+")
		if len(want) < 12 && len(s) == 3 && len(name) < 256 && allowed(id) && s[0] >= 16 && s[0] <= 1920 && s[1] >= 16 && s[1] <= 1200 {
			want[name] = size{s[0], s[1], large}
		}
	}
	w.mu.Lock()
	for name, s := range want {
		if w.want[name] != s {
			delete(w.sent, name)
			delete(w.drawn, name)
		}
	}
	w.want, w.waits = want, time.Time{}
	w.mu.Unlock()
	w.poke()
}

// plays is told once the screen knows of it, so that no picture is there before its song.
func (w *watch) plays(arts map[string]string) {
	w.mu.Lock()
	w.arts = arts
	w.mu.Unlock()
	w.poke()
}

func (w *watch) got() {
	w.mu.Lock()
	w.waits = time.Time{}
	w.mu.Unlock()
	w.poke()
}

// next is the one whose turn it is, and how long until then.
func (w *watch) next(large bool) (string, size, time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()
	now, name, due := time.Now(), "", time.Time{}
	for _, n := range sorted(w.want) {
		s := w.want[n]
		if s.large != large {
			continue
		}
		at := w.sent[n].Add(largeGap)
		if !large {
			at = w.sent[n].Add(smallGap)
		}
		if domain(n) == "media_player" {
			if art := w.arts[n]; art == "" || art == w.drawn[n] {
				continue
			} else if w.drawn[n] != "" {
				at = now
			}
		}
		if name == "" || at.Before(due) {
			name, due = n, at
		}
	}
	if name == "" {
		return "", size{}, time.Minute
	}
	if large && !w.waits.IsZero() && w.waits.Add(slowest).After(due) {
		due = w.waits.Add(slowest)
	}
	if wait := due.Sub(now); wait > 0 {
		return name, w.want[name], wait
	}
	w.sent[name] = now
	return name, w.want[name], 0
}

func (w *watch) each(ctx context.Context, large bool) {
	nudge := w.nudge[0]
	if large {
		nudge = w.nudge[1]
	}
	pause := func(d time.Duration) {
		select {
		case <-ctx.Done():
		case <-nudge:
		case <-time.After(d):
		}
	}
	for ctx.Err() == nil {
		name, s, wait := w.next(large)
		if wait > 0 {
			pause(wait)
			continue
		}
		id, art := strings.TrimSuffix(name, "+"), ""
		if domain(id) == "media_player" {
			w.mu.Lock()
			art = w.arts[id]
			w.mu.Unlock()
		}
		quality := 65
		if large || art != "" {
			quality = 74
		}
		b, err := w.l.picture(ctx, id, s.w, s.h, quality)
		w.mu.Lock()
		still := w.want[name] == s
		if art != "" {
			w.drawn[name] = art // or it would be asked for again and again
		}
		if err == nil && still && large {
			w.waits = time.Now()
		}
		w.mu.Unlock()
		switch {
		case err != nil && large: // it does not answer: not too often
			select {
			case <-ctx.Done():
			case <-time.After(2 * time.Second):
			}
		case err == nil && still:
			if w.send(slices.Concat([]byte{byte(len(name))}, []byte(name), b)) != nil {
				return
			}
		}
	}
}
