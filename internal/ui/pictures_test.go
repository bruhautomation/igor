package ui

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/bruhautomation/igor/internal/face"
	"github.com/bruhautomation/igor/internal/settings"
)

// pictured waits until there is no picture left to be drawn.
func (b *bench) pictured() {
	b.t.Helper()
	for end := time.Now().Add(30 * time.Second); ; {
		b.run(100 * time.Millisecond)
		if !b.pics.busy && len(b.pics.want) == 0 {
			return
		}
		if time.Now().After(end) {
			b.t.Fatal("the pictures never came")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// choose touches the part with this name.
func (b *bench) choose(id string) {
	b.t.Helper()
	for _, p := range b.sets.parts {
		if p.id == id {
			b.tap(p.r.Min.X+p.r.Dx()/2, p.r.Min.Y+min(p.r.Dy()/2, 30))
			return
		}
	}
	b.t.Fatalf("%s is not there", id)
}

// A home screen is chosen by its picture, which shows what this device would: without what is off, and with one's own.
func TestPictures(t *testing.T) {
	for _, size := range [][2]int{{1280, 800}, {800, 1280}} {
		b := newBench(t, size[0], size[1])
		b.Own = face.Open("")
		if err := b.Own.Put(face.Pack{ID: "own-words", Kind: "face", Doc: []byte(`{"igor":1,"name":"My words","use":["home","screensaver"],"parts":[{"kind":"text","at":[10,10,80,80],"text":"Hello","size":30}]}`)}); err != nil {
			t.Fatal(err)
		}
		b.Set.OfferOwn(func(use string) []settings.Option { return b.Own.Offers(use) })
		b.run(6 * time.Second)
		b.open("home")
		b.run(time.Second)
		b.pictured()
		b.shoot("pictures-now")
		if b.pics.are["home.style=clock"].m == nil || len(b.pics.are) != 1 {
			t.Fatalf("closed, it shows the one that is used: %d", len(b.pics.are))
		}
		b.choose("home.style")
		b.run(300 * time.Millisecond)
		b.pictured()
		b.shoot("pictures-all")
		own := b.pics.are["home.style=own-words"].m
		if own == nil || bytes.Equal(own.Pix, b.pics.are["home.style=clock"].m.Pix) {
			t.Fatal("their own one has no picture of its own")
		}
		b.choose("home.style=own-words")
		b.run(300 * time.Millisecond)
		if is := b.Set.Str("home.style"); is != "own-words" {
			t.Fatalf("touching a picture chose %q", is)
		}

		// what is off is in no picture
		was := b.pics.are["home.style=clock"].m
		b.set("weather.on", false)
		b.run(300 * time.Millisecond)
		b.pictured()
		if is := b.pics.are["home.style=clock"].m; bytes.Equal(is.Pix, was.Pix) {
			t.Error("the weather is off, and the picture still has it")
		}

		b.open("screensaver")
		b.run(time.Second)
		b.choose("saver.kind")
		b.run(300 * time.Millisecond)
		b.pictured()
		b.shoot("pictures-saver")
		for id, p := range b.pics.are {
			if p.m == nil {
				t.Errorf("%s was not drawn", id)
			}
			if strings.HasPrefix(id, "saver.kind=") && p.m.Rect.Dx() > 800 {
				t.Errorf("%s is %v, larger than it needs to be", id, p.m.Rect)
			}
		}
	}
}
