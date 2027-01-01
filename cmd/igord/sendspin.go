package main

import (
	"context"
	"path/filepath"
	"time"

	esphome "github.com/ygelfand/go-esphome-device"

	"github.com/bruhautomation/openigor/internal/audio"
	"github.com/bruhautomation/openigor/internal/ha"
	"github.com/bruhautomation/openigor/internal/sendspin"
	"github.com/bruhautomation/openigor/internal/ui"
)

// speaker makes the device one of Music Assistant's. What it answers ends that.
func (g *igor) speaker(state, at string) (stop func()) {
	if g.mix == nil || at == "" {
		return func() {}
	}
	d := g.dev
	g.far = sendspin.New(sendspin.Options{
		Name: func() string { return g.set.Str("device.name") }, Node: g.id.Node, MAC: g.id.MAC, Maker: d.Maker, Model: d.Model, Version: Version,
		Addr: at, Keys: filepath.Join(state, "music-keys.json"), Addresses: ha.Addresses,
		Level:  func() (int, bool) { return int(g.set.Num("sound.level") + .5), g.hushed.Load() },
		Volume: func(v int) { _ = g.set.Set("sound.level", float64(v)) },
		Mute:   g.mute,
		Wake:   g.mix.Wake,
		Tell: func(s sendspin.State) {
			if _, paused := g.mix.Has(); s.Playing && paused { // what was held here gives way
				g.mix.StopMusic()
			}
			g.playing()
		},
	})
	g.far.Delay(time.Duration(g.set.Num("music.delay")) * time.Millisecond)
	g.mix.Timed(audio.Either{&g.radio.loose, g.far})
	g.farAgain = make(chan struct{}, 1)
	over := make(chan struct{})
	go func() {
		defer close(over)
		for g.ctx.Err() == nil {
			ctx, off := context.WithCancel(g.ctx)
			gone := make(chan struct{})
			go func() {
				defer close(gone)
				if g.set.Is("music.assistant") {
					g.far.Run(ctx)
				}
			}()
			select {
			case <-g.ctx.Done():
			case <-g.farAgain:
			}
			off()
			<-gone
		}
	}()
	return func() {
		select {
		case <-over:
		case <-time.After(time.Second):
		}
	}
}

// speakerSet passes on a setting that Music Assistant's side depends on.
func (g *igor) speakerSet(k string) {
	if g.far == nil {
		return
	}
	switch k {
	case "sound.level":
		g.far.Changed()
	case "music.delay":
		g.far.Delay(time.Duration(g.set.Num(k)) * time.Millisecond)
	case "music.assistant", "device.name":
		select {
		case g.farAgain <- struct{}{}:
		default:
		}
	}
}

// playing shows what Music Assistant plays here, unless there is music of another kind.
func (g *igor) playing() {
	if g.phone() || g.far == nil {
		return
	}
	if music, _ := g.mix.Has(); music {
		return
	}
	s := g.far.State()
	g.mu.Lock()
	g.music.paused = s.Paused
	g.mu.Unlock()
	is := esphome.MediaPlayerIdle
	title := s.Title
	if s.Playing {
		is = esphome.MediaPlayerPlaying
	} else if s.Paused {
		is = esphome.MediaPlayerPaused
	} else {
		title = ""
	}
	if title != "" && s.Artist != "" {
		title += " · " + s.Artist
	}
	g.player.SetState(is)
	g.post(func(u *ui.Shell) { u.Media = ui.Media{Playing: s.Playing, Paused: s.Paused, Title: title} })
}

// farther hands play, pause and stop to Music Assistant when it is its music that is meant.
func (g *igor) farther(what string) bool {
	if g.press(what) {
		return true
	}
	if g.far == nil {
		return false
	}
	music, _ := g.mix.Has()
	return !music && g.far.Do(what)
}

// mute silences everything but an alarm until somebody changes the volume.
func (g *igor) mute(on bool) {
	if g.hushed.Swap(on) == on {
		return
	}
	if !g.ringing.Load() {
		g.mix.Volume(g.loud())
	}
	g.player.SetMuted(on)
	if g.far != nil {
		g.far.Changed()
	}
}
