package main

import (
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
	if _, err := os.Stat(d); err != nil || g.dev.Screen == nil {
		return nil
	}
	p := &live.Player{Decoder: d, Stream: g.line.Stream, Show: func(m live.Picture) {
		g.post(func(s *ui.Shell) { s.Live(m.Camera, m.Image) })
	}}
	p.Setup()
	go p.Run(g.ctx)
	return p.Want
}
