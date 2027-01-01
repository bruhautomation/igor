package main

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"testing"

	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/settings"
)

// The camera gives nothing until it is turned on, nothing while the microphone is off, and stops at once.
func TestCamera(t *testing.T) {
	g := &igor{ctx: context.Background(), dev: pretend("640x400+camera")}
	var err error
	if g.set, err = settings.Open(t.TempDir(), func(w string) bool { return w == "camera" || w == "mic" }); err != nil {
		t.Fatal(err)
	}
	if b, err := g.picture(); err == nil || b != nil || g.dev.Camera.On() {
		t.Fatal("it sees although nobody turned it on")
	}
	_ = g.set.Set("camera.on", true)
	b, err := g.picture()
	if err != nil {
		t.Fatal(err)
	}
	if m, err := jpeg.Decode(bytes.NewReader(b)); err != nil || m.Bounds().Dx() < 100 {
		t.Fatal(m, err)
	}
	_ = g.set.Set("voice.mute", true)
	if b, err := g.picture(); err == nil || b != nil {
		t.Fatal("it sees although the microphone is off")
	}
	_ = g.set.Set("voice.mute", false)
	_ = g.set.Set("camera.on", false)
	g.changed("camera.on")
	if g.dev.Camera.On() {
		t.Fatal("it is still on")
	}
	if g := (&igor{dev: pretend("640x400")}); g.dev.Camera != nil || g.sees() == nil {
		t.Fatal("a device without one has one")
	}
}

// Only the chosen one of two cameras sees, and the other goes off.
func TestTwoCameras(t *testing.T) {
	g := &igor{ctx: context.Background(), dev: pretend("640x400+camera")}
	g.dev.Behind = &still{}
	var err error
	if g.set, err = settings.Open(t.TempDir(), func(w string) bool { return w == "camera" || w == "cameras" }); err != nil {
		t.Fatal(err)
	}
	_ = g.set.Set("camera.on", true)
	if _, err := g.picture(); err != nil || !g.dev.Camera.On() || g.dev.Behind.On() {
		t.Fatal("the one in front does not see first", err)
	}
	_ = g.set.Set("camera.which", "back")
	g.changed("camera.which")
	if g.dev.Camera.On() {
		t.Fatal("the one in front is still on")
	}
	if _, err := g.picture(); err != nil || g.dev.Camera.On() || !g.dev.Behind.On() {
		t.Fatal("the one on the back does not see", err)
	}
	_ = g.set.Set("camera.on", false)
	g.changed("camera.on")
	if g.dev.Behind.On() {
		t.Fatal("the one on the back is still on")
	}
}

// turned takes the upper left corner round to the right.
func TestTurned(t *testing.T) {
	m := image.NewRGBA(image.Rect(0, 0, 5, 3))
	copy(m.Pix, []byte{9, 8, 7, 255})
	for turn, at := range map[hw.Turn]image.Point{0: {0, 0}, 90: {2, 0}, 180: {4, 2}, 270: {0, 4}} {
		o := turned(m, turn)
		if want := image.Pt(5, 3); turn%180 != 0 && o.Rect.Max != image.Pt(3, 5) || turn%180 == 0 && o.Rect.Max != want {
			t.Error(turn, o.Rect)
		}
		if c := o.RGBAAt(at.X, at.Y); c.R != 9 || c.B != 7 {
			t.Error(turn, "the corner is not at", at)
		}
	}
}
