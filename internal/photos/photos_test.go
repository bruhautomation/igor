package photos

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/settings"
)

// picture is red in its top left quarter and blue elsewhere, as a JPEG that says how it was held.
func picture(w, h, held int) []byte {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{0, 0, 255, 255}
			if x < w/2 && y < h/2 {
				c = color.RGBA{255, 0, 0, 255}
			}
			m.SetRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	_ = jpeg.Encode(&b, m, &jpeg.Options{Quality: 95})
	if held == 0 {
		return b.Bytes()
	}
	exif := append([]byte("Exif\x00\x00II*\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00"), byte(held), 0, 0, 0, 0, 0, 0, 0)
	out := append([]byte{0xff, 0xd8, 0xff, 0xe1, 0, byte(len(exif) + 2)}, exif...)
	return append(out, b.Bytes()[2:]...)
}

// Where the red quarter must be after the photo is turned the way it was held.
func TestUpright(t *testing.T) {
	for held, at := range map[int]image.Point{0: {0, 0}, 1: {0, 0}, 2: {1, 0}, 3: {1, 1}, 4: {0, 1}, 5: {0, 0}, 6: {1, 0}, 7: {1, 1}, 8: {0, 1}} {
		m, err := Decode(picture(160, 80, held), 1000)
		if err != nil {
			t.Fatal(err)
		}
		w, h := m.Rect.Dx(), m.Rect.Dy()
		if tall := h > w; tall != (held >= 5) {
			t.Errorf("held %d: %dx%d", held, w, h)
		}
		for y := range 2 {
			for x := range 2 {
				c := m.RGBAAt(w/4+x*w/2, h/4+y*h/2)
				if red := c.R > 128; red != (at == image.Pt(x, y)) {
					t.Errorf("held %d: quarter %d,%d is %v", held, x, y, c)
				}
			}
		}
	}
	if m, err := Decode(picture(3000, 1500, 6), 400); err != nil || m.Rect.Dx() != 200 || m.Rect.Dy() != 400 {
		t.Error("a large one became", m.Rect, err)
	}
}

func album(t *testing.T, fit string, files ...[]byte) *Album {
	t.Helper()
	set, err := settings.Open(t.TempDir(), func(string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]any{"photos.fit": fit, "photos.order": "name", "photos.move": false} {
		if err := set.Set(k, v); err != nil {
			t.Fatal(k, err)
		}
	}
	a := &Album{Set: set,
		List: func(context.Context, string) (ids []string, err error) {
			for i := range files {
				ids = append(ids, string(rune('a'+i)))
			}
			return ids, nil
		},
		Fetch: func(_ context.Context, id string) ([]byte, error) {
			if f := files[id[0]-'a']; f != nil {
				return f, nil
			}
			return nil, errors.New("gone")
		}}
	a.Setup()
	return a
}

// Every way of fitting covers the whole screen, whichever way screen and photo lie.
func TestFits(t *testing.T) {
	for _, fit := range []string{"smart", "fill", "whole"} {
		for _, screen := range [][2]int{{640, 360}, {360, 640}} {
			for _, photo := range [][2]int{{400, 300}, {300, 400}, {900, 200}} {
				p := picture(photo[0], photo[1], 0)
				r := album(t, fit, p, p).make(context.Background(), screen[0], screen[1])
				if r == nil || r.Image.Rect.Dx() != screen[0] || r.Image.Rect.Dy() != screen[1] {
					t.Fatal(fit, screen, photo, "gave nothing, or the wrong size")
				}
				for _, at := range []image.Point{{1, 1}, {screen[0] - 2, 1}, {1, screen[1] - 2}, {screen[0] - 2, screen[1] - 2}} {
					if c := r.Image.RGBAAt(at.X, at.Y); int(c.R)+int(c.B) < 60 {
						t.Errorf("%s, screen %v, photo %v: nothing at %v", fit, screen, photo, at)
					}
				}
			}
		}
	}
}

// A file that is gone or broken is passed over.
func TestBadFiles(t *testing.T) {
	if r := album(t, "fill", nil, []byte("not a photo"), picture(300, 200, 0)).make(context.Background(), 320, 180); r == nil {
		t.Error("the good one was not reached")
	}
	if r := album(t, "fill").make(context.Background(), 320, 180); r != nil {
		t.Error("a photo out of an empty folder")
	}
}

func FuzzTurned(f *testing.F) {
	f.Add(picture(16, 8, 6))
	f.Add([]byte("\xff\xd8\xff\xe1\x00\x16Exif\x00\x00MM\x00*\xff\xff\xff\xff"))
	f.Fuzz(func(t *testing.T, b []byte) {
		if v := turned(b); v < 1 || v > 8 {
			t.Error(v)
		}
	})
}

func TestPNG(t *testing.T) {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewGray(image.Rect(0, 0, 10, 20)))
	if m, err := Decode(b.Bytes(), 100); err != nil || m.Rect.Dy() != 20 {
		t.Error(err)
	}
}

// Turning back shows what was there before, and forward goes on where it was.
func TestTurn(t *testing.T) {
	var files [][]byte
	for i := range 6 {
		files = append(files, picture(320+i, 180, 0))
	}
	a := album(t, "fill", files...)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go a.Run(ctx)
	next := func() string {
		t.Helper()
		for range 400 {
			if r := a.Next(320, 180); r != nil {
				a.mu.Lock()
				a.rest = time.Time{}
				a.mu.Unlock()
				return r.ids[0]
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("no photo came")
		return ""
	}
	said := ""
	for range 4 {
		said += next()
	}
	for a.Turn(true) {
		said += next()
	}
	for range 5 {
		if !a.Turn(false) {
			t.Fatal("there is always a next one")
		}
		said += next()
	}
	if said != "abcdcbabcdef" {
		t.Error("it went", said)
	}
}

// Two that lie the same way are shown together, though others come between them; those get their turn.
func TestTogether(t *testing.T) {
	wide, tall := picture(320, 180, 0), picture(180, 320, 0)
	for _, c := range []struct {
		w, h  int
		files [][]byte
		want  string
	}{
		{180, 320, [][]byte{wide, tall, tall, wide, tall, wide, wide}, "ad b c e fg"},
		{320, 180, [][]byte{tall, wide, wide, tall, wide, tall, tall}, "ad b c e fg"},
		{180, 320, [][]byte{wide, tall}, "a b"},
	} {
		a := album(t, "smart", c.files...)
		_ = a.Set.Set("photos.order", "shuffle")
		a.pick(context.Background())
		a.order = nil
		for i := range c.files {
			a.order = append(a.order, i)
		}
		said := ""
		for len(said) < len(c.want) {
			r := a.make(context.Background(), c.w, c.h)
			if r == nil {
				t.Fatal("no photo")
			}
			if said != "" {
				said += " "
			}
			for _, id := range r.ids {
				said += id
			}
			if len(r.ids) == 2 {
				// red begins each of the two
				x, y := 0, c.h/2+4
				if c.w > c.h {
					x, y = c.w/2+4, 0
				}
				if p, q := r.Image.RGBAAt(2, 2), r.Image.RGBAAt(x+2, y+2); p.R < 128 || q.R < 128 {
					t.Error("the two are not where they belong", p, q)
				}
			}
		}
		if said != c.want {
			t.Errorf("%dx%d: %q, not %q", c.w, c.h, said, c.want)
		}
	}
}

// Only photos of the shape that was asked for are shown, however they were held; a square one always is.
func TestOnly(t *testing.T) {
	files := [][]byte{picture(320, 180, 0), picture(180, 320, 0), picture(200, 200, 0), picture(320, 180, 6)}
	for _, c := range []struct {
		only string
		w, h int
		want string
	}{{"all", 180, 320, "abcd"}, {"landscape", 180, 320, "ac"}, {"portrait", 320, 180, "bcd"}, {"match", 320, 180, "ac"}, {"match", 180, 320, "bcd"}} {
		a := album(t, "fill", files...)
		_ = a.Set.Set("photos.only", c.only)
		_ = a.Set.Set("photos.pair", "never")
		said := ""
		for range c.want {
			if r := a.make(context.Background(), c.w, c.h); r != nil {
				said += r.ids[0]
			}
		}
		if said != c.want {
			t.Errorf("%s on %dx%d: %q, not %q", c.only, c.w, c.h, said, c.want)
		}
	}
	a := album(t, "fill", files[0])
	_ = a.Set.Set("photos.only", "portrait")
	if a.make(context.Background(), 320, 180) != nil {
		t.Error("a photo that was not asked for")
	}
}

// Every press counts, however fast they come, and those around the one that is shown are there at once.
func TestTurnFast(t *testing.T) {
	var files [][]byte
	for i := range 12 {
		files = append(files, picture(320+i, 180, 0))
	}
	a := album(t, "fill", files...)
	slow := a.Fetch
	a.Fetch = func(ctx context.Context, id string) ([]byte, error) {
		time.Sleep(60 * time.Millisecond)
		return slow(ctx, id)
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go a.Run(ctx)
	next := func(within time.Duration) string {
		t.Helper()
		for began := time.Now(); time.Since(began) < within; time.Sleep(2 * time.Millisecond) {
			if r := a.Next(320, 180); r != nil {
				a.mu.Lock()
				a.rest = time.Time{}
				a.mu.Unlock()
				a.stir()
				return r.ids[0]
			}
		}
		t.Fatalf("no photo came within %v", within)
		return ""
	}
	settle := func() {
		t.Helper()
		for range 400 {
			a.mu.Lock()
			_, _, any := a.lacks()
			a.mu.Unlock()
			if !any {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("it never has enough")
	}
	if id := next(5 * time.Second); id != "a" {
		t.Fatal(id)
	}
	settle()
	for _, c := range []struct {
		turns string // f on, b back, all at once
		want  string
	}{{"f", "b"}, {"ff", "d"}, {"b", "c"}, {"bb", "a"}, {"b", ""}, {"fff", "d"}, {"fb", "d"}, {"f", "e"}, {"bbbb", "a"}} {
		any := false
		for _, w := range c.turns {
			any = a.Turn(w == 'b') || any
		}
		if c.want == "" {
			if any {
				t.Error("there is nothing before the first")
			}
			continue
		}
		if id := next(50 * time.Millisecond); id != c.want { // faster than any can be fetched
			t.Errorf("%s: %s, not %s", c.turns, id, c.want)
		}
		settle()
	}
}
