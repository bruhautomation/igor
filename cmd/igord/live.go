package main

import (
	"context"
	"os"
	"path/filepath"

	"github.com/bruhautomation/openigor/internal/live"
	"github.com/bruhautomation/openigor/internal/ui"
)

var decoder string

// watchLive starts the player of live video, where there is something to decode it with.
func (g *igor) watchLive() func(string, int, int) {
	d := decoder
	if d == "" {
		me, _ := os.Executable()
		d = filepath.Join(filepath.Dir(me), "ffmpeg")
	}
	if _, err := os.Stat(d); err != nil { // Android lets an app run only what is named like a library
		d = filepath.Join(filepath.Dir(d), "libffmpeg.so")
		_, err = os.Stat(d)
		if err != nil && g.dev.Video == nil {
			return nil
		}
	}
	if g.dev.Screen == nil {
		return nil
	}
	var open live.Opener
	if v := g.dev.Video; v != nil {
		open = func(ctx context.Context, url string, w, h int) (live.Source, error) { return v(ctx, url, w, h) }
	}
	p := &live.Player{Decoder: d, Open: open, Through: g.dev.Host != nil, Stream: g.line.Stream, Show: func(m live.Picture) {
		g.post(func(s *ui.Shell) { s.Live(m.Camera, m.Image) })
	}}
	p.Setup()
	go p.Run(g.ctx)
	return p.Want
}
