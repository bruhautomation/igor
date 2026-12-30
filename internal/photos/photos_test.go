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
