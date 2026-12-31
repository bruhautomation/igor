package main

import (
	"bytes"
	"context"
	"errors"
	"image/jpeg"
	"time"

	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/ui"
)

// The device's own camera. It is off until somebody turns it on in the settings, on only while a picture
// is asked for, and then the screen shows a small sign.

// eye is the camera that is chosen.
func (g *igor) eye() hw.Camera {
	if g.dev.Behind != nil && g.set.Str("camera.which") == "back" {
		return g.dev.Behind
	}
	return g.dev.Camera
}

// blind stops both, the one that was chosen before too.
func (g *igor) blind() {
	for _, c := range []hw.Camera{g.dev.Camera, g.dev.Behind} {
		if c != nil {
			c.Stop()
		}
	}
}

// sees says why there is no picture to be had, or nil.
func (g *igor) sees() error {
	switch {
	case g.dev.Camera == nil:
		return errors.New("this device has no camera")
	case !g.set.Is("camera.on"):
		return errors.New("the camera is turned off")
	case g.set.Is("voice.mute"):
		return errors.New("the camera is off while the microphone is off")
	}
	return nil
}

// picture is what the camera sees now, as a JPEG.
func (g *igor) picture() ([]byte, error) {
	if err := g.sees(); err != nil {
		return nil, err
	}
	g.sign()
	ctx, stop := context.WithTimeout(g.ctx, 5*time.Second)
	defer stop()
	m, err := g.eye().Picture(ctx)
	if off := g.sees(); off != nil { // somebody turned it off in the meantime
		g.blind()
		return nil, off
	}
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	err = jpeg.Encode(&b, m, &jpeg.Options{Quality: 85})
	return b.Bytes(), err
}

// sign shows on the screen that the camera is on, for as long as it is.
func (g *igor) sign() {
	if g.signs.Swap(true) {
		return
	}
	show := func(on bool) { g.post(func(s *ui.Shell) { s.Watched = on }) }
	show(true)
	go func() {
		defer func() { g.signs.Store(false); show(false) }()
		for calm := 0; calm < 4; calm++ { // it takes a moment to start
			select {
			case <-g.ctx.Done():
				return
			case <-time.After(400 * time.Millisecond):
			}
			if g.eye().On() {
				calm = 0
			}
		}
	}()
}
