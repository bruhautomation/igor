package panel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"math"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/bruhautomation/igor/internal/paint"
	"github.com/bruhautomation/igor/internal/photos"
	"github.com/bruhautomation/igor/internal/settings"
	"github.com/bruhautomation/igor/internal/ui"
)

// previews are the screens somebody looks at in the panel. Each goes on for as long as it is asked for.
type previews struct {
	mu   sync.Mutex
	by   map[string]*seeing
	pics map[string]*pictures
}

type seeing struct {
	mu   sync.Mutex
	is   *ui.Preview
	of   string // what it was asked to be
	last time.Time
	stop context.CancelFunc
}

type pictures struct {
	once sync.Once
	at   time.Time
	all  [][]byte
}

const mostSeen = 8

func (p *Panel) preview(w http.ResponseWriter, r *http.Request) {
	var q struct {
		ID   string // of who looks, to go on with the same one; "" for a single picture
		Set  map[string]any
		Show string
		W, H int
		Wide int // how wide the picture is to be
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&q); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !slices.Contains(ui.Shows, q.Show) || q.W < 100 || q.H < 100 || q.W > 8000 || q.H > 8000 || len(q.ID) > 40 {
		http.Error(w, "There is no such picture.", http.StatusBadRequest)
		return
	}
	// The shape is the device's, the size what is wanted here.
	k := float64(min(max(q.Wide, 160), 1280)) / float64(max(q.W, q.H))
	q.W, q.H = max(int(float64(q.W)*k), 64)&^1, max(int(float64(q.H)*k), 64)&^1
	of, _ := json.Marshal([]any{q.Set, q.Show, q.W, q.H})
	own := p.faced(r.Context(), q.Set)
	s := p.see(q.ID, string(of), func() (*ui.Preview, context.CancelFunc) {
		set := settings.Memory(q.Set)
		ctx, stop := context.WithCancel(context.Background())
		photo := p.album(ctx, set, q.W, q.H, q.Show)
		return ui.NewPreviewOf(own, set, q.Show, q.W, q.H, time.Now(), nil, p.plan(set), photo), stop
	})
	s.mu.Lock()
	m := s.is.Frame(time.Now())
	s.mu.Unlock()
	if q.ID == "" {
		s.stop()
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, &jpeg.Options{Quality: 84}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Content-Length", strconv.Itoa(b.Len()))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(b.Bytes())
}

// see finds the preview somebody looks at already, or makes it.
func (p *Panel) see(id, of string, fresh func() (*ui.Preview, context.CancelFunc)) *seeing {
	v := &p.seen
	if id != "" {
		v.mu.Lock()
		if v.by == nil {
			v.by = map[string]*seeing{}
		}
		s := v.by[id]
		if s != nil && s.of == of {
			s.last = time.Now()
			v.mu.Unlock()
			return s
		}
		v.mu.Unlock()
	}
	s := &seeing{of: of, last: time.Now()}
	s.is, s.stop = fresh()
	if id == "" {
		return s
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if was := v.by[id]; was != nil {
		was.stop()
	}
	v.by[id] = s
	for len(v.by) > mostSeen { // the one that was not looked at for longest
		old := id
		for k, o := range v.by {
			if o.last.Before(v.by[old].last) {
				old = k
			}
		}
		v.by[old].stop()
		delete(v.by, old)
	}
	return s
}

// album is where a preview's photos come from: the folder the settings name, or, without one, a few
// painted ones.
func (p *Panel) album(ctx context.Context, set *settings.Store, w, h int, show string) func(int, int) *ui.Photo {
	uses := show == "saver" && set.Str("saver.kind") == "photos" || show == "saver" && set.Str("saver.kind") == "mix" ||
		show == "nightsaver" && (set.Str("night.saver") == "photos" || set.Str("night.saver") == "same" && set.Str("saver.kind") != "clock")
	if !uses {
		return func(int, int) *ui.Photo { return nil }
	}
	pics := p.pictures(set.Str("photos.from"))
	a := &photos.Album{Set: set,
		List: func(context.Context, string) (ids []string, err error) {
			for i := range pics {
				ids = append(ids, strconv.Itoa(i))
			}
			return ids, nil
		},
		Fetch: func(_ context.Context, id string) ([]byte, error) {
			if i, err := strconv.Atoi(id); err == nil && i < len(pics) {
				return pics[i], nil
			}
			return nil, errors.New("there is no such photo")
		}}
	a.Setup()
	go a.Run(ctx)
	for range 60 { // the first picture is to have one
		if a.Warm(w, h) {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	return func(w, h int) *ui.Photo {
		if r := a.Next(w, h); r != nil {
			return &ui.Photo{Image: r.Image, Whole: r.Whole}
		}
		return nil
	}
}

// pictures are a few of a folder, kept for half an hour.
func (p *Panel) pictures(folder string) [][]byte {
	v := &p.seen
	v.mu.Lock()
	if v.pics == nil {
		v.pics = map[string]*pictures{}
	}
	c := v.pics[folder]
	if c == nil || time.Since(c.at) > 30*time.Minute {
		if len(v.pics) > 4 {
			clear(v.pics)
		}
		c = &pictures{at: time.Now()}
		v.pics[folder] = c
	}
	v.mu.Unlock()
	c.once.Do(func() {
		var all [][]byte
		if p.Photos != nil {
			all, _ = p.Photos(context.Background(), folder, 6)
		}
		for _, b := range all { // small ones are enough, and quick
			if m, err := photos.Decode(b, 900); err == nil {
				var o bytes.Buffer
				if jpeg.Encode(&o, m, &jpeg.Options{Quality: 88}) == nil {
					c.all = append(c.all, o.Bytes())
				}
			}
		}
		if len(c.all) == 0 {
			for i := range 4 {
				c.all = append(c.all, painted(i))
			}
		}
	})
	return c.all
}

// painted is a made-up photo of hills in the evening; every other one is upright.
func painted(i int) []byte {
	w, h := 900, 600
	if i%2 == 1 {
		w, h = 600, 900
	}
	sky := [][2]uint32{{0x27466e, 0xf2b27a}, {0x1d5c6e, 0xe9d6a0}, {0x4a3a6e, 0xf09a8a}, {0x2f6b8f, 0xdfe9d0}}[i%4]
	c := paint.New(w, h)
	c.Fade(c.Rect, paint.Hex(sky[0]), paint.Hex(sky[1]))
	c.Glow(float32(w)*.7, float32(h)*.55, float32(w)*.5, paint.Hex(0xfff0c8).At(.5))
	c.Disc(float32(w)*.7, float32(h)*.55, float32(h)*.05, paint.Hex(0xfff6e0))
	for k, col := range []uint32{0x5a6f86, 0x3c5468, 0x243848, 0x14222c} {
		for x := 0; x < w; x += 2 {
			t := float64(x) / float64(w) * 6
			y := float64(h) * (.6 + .1*float64(k) - .06*math.Sin(t*(.8+float64(k)*.4)+float64(i*2+k)) - .02*math.Sin(t*3.1+float64(k*3)))
			c.Fill(image.Rect(x, int(y), x+2, h), paint.Hex(col))
		}
	}
	var o bytes.Buffer
	_ = jpeg.Encode(&o, c.RGBA, &jpeg.Options{Quality: 90})
	return o.Bytes()
}
