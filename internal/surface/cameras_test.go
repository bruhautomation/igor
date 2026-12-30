package surface

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
	"time"
)

func plain(w, h int, c color.RGBA) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(m, m.Rect, &image.Uniform{c}, image.Point{}, draw.Src)
	return m
}

// What a new picture changes on the glass is that picture, and the whole glass when one covers it.
func TestCameras(t *testing.T) {
	for _, size := range [][2]int{{1280, 720}, {720, 1280}} {
		s := New(size[0], size[1])
		at := [4]Num{num(58), num(90), num(1164), num(542)}
		s.SetRoom(Room{Pages: []Page{{Name: "Cameras", Parts: []Elem{{Kind: "cameras", At: at,
			List: []Row{{K: "camera.a", Name: "A"}, {K: "camera.b", Name: "B"}, {K: "camera.c", Name: "C"}}}}}}})
		for i := 0; i < 500 && s.Building(); i++ {
			s.Step()
			time.Sleep(5 * time.Millisecond)
		}
		s.Step()
		want := s.Watching()
		if len(want) != 4 {
			t.Fatalf("%v: it wants %v", size, want)
		}
		red, blue := color.RGBA{200, 0, 0, 255}, color.RGBA{0, 0, 200, 255}
		z := want["camera.b"]
		s.SetFrame("camera.b", false, plain(z[0], z[1], blue))
		d, _ := s.Step()
		if len(d) != 1 || d[0].Dx() > z[0]+2 || d[0].Dy() > z[1]+2 {
			t.Errorf("%v: a small picture redrew %v", size, d)
		}
		mid := d[0].Min.Add(d[0].Size().Div(2))
		if got := s.Canvas.RGBAAt(mid.X, mid.Y); got != blue {
			t.Errorf("%v: the small picture is %v", size, got)
		}
		s.wide = true
		z = s.Watching()["camera.a+"]
		s.SetFrame("camera.a", true, plain(z[0], z[1], red))
		if d, _ = s.Step(); len(d) != 1 || d[0] != s.Canvas.Rect {
			t.Errorf("%v: the wide picture redrew %v", size, d)
		}
		for _, p := range []image.Point{{2, size[1] / 2}, {size[0] - 2, size[1] / 2}, mid} {
			y := (size[1] - z[1]) / 2
			if got := s.Canvas.RGBAAt(p.X, p.Y); p.Y > y && p.Y < y+z[1] && got != red {
				t.Errorf("%v: wide, %v is %v", size, p, got)
			}
		}
		s.wide = false
		if d, _ = s.Step(); len(d) == 0 {
			t.Errorf("%v: nothing redrawn on the way back", size)
		}
		if got := s.Canvas.RGBAAt(mid.X, mid.Y); got != blue {
			t.Errorf("%v: back again, the small picture is %v", size, got)
		}
	}
}
