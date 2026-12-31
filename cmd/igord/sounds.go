package main

import (
	"errors"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/bruhautomation/openigor/internal/audio"
	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/settings"
	"github.com/bruhautomation/openigor/internal/surface"
)

// Which sound a device makes, and when. The settings say which; internal/audio has them.

// shelve opens the library, and has what was chosen ready before it is wanted.
func (g *igor) shelve(state string) {
	g.shelf = audio.Shelf(filepath.Join(state, "sounds"))
	g.offer()
	go func() {
		for _, d := range g.set.Moments() {
			g.shelf.Sound(g.set.Sound(d.Key))
		}
		for _, k := range []string{surface.Tap, surface.Notch, surface.Swipe} {
			g.shelf.Press(g.set.Sound("sound."+k), 0, 0)
		}
	}()
}

// touched plays what a finger did: surface.Tap, Notch or Swipe, and which key or notch it was.
func (g *igor) touched(what string, which int, k float64) {
	if g.mix == nil {
		return
	}
	if s := g.shelf.Press(g.set.Sound("sound."+what), which, k); s != nil {
		g.mix.Effect(s)
	}
}

// offer has the settings know the owner's own sounds.
func (g *igor) offer() {
	var own []settings.Option
	for id, name := range g.shelf.Own() {
		own = append(own, settings.Option{Value: id, Name: name})
	}
	slices.SortFunc(own, func(a, b settings.Option) int {
		return strings.Compare(strings.ToLower(a.Name)+a.Value, strings.ToLower(b.Name)+b.Value)
	})
	g.set.OfferSounds(own)
}

// sound is what was chosen for a moment, or what it began with when that is gone; nil for none.
func (g *igor) sound(key string) []int16 {
	if g.shelf == nil {
		return nil
	}
	get := g.shelf.Sound
	if g.set.Kind(key) == settings.Loop {
		get = g.shelf.Loop
	}
	id := g.set.Sound(key)
	if id == "none" || id == "" {
		return nil
	}
	if s := get(id); s != nil {
		return s
	}
	was, _ := g.set.Default(key).(string)
	return get(g.set.Named(key, was))
}

// chime plays the sound of a moment. At night it keeps still, if that was wished for, unless something went wrong.
func (g *igor) chime(key string) {
	if g.mix == nil {
		return
	}
	if key == "sound.start" && !g.greets(time.Now()) || key != "sound.sorry" && g.set.Is("night.quiet") && g.set.Night(time.Now()) {
		return
	}
	if key == "sound.step" && g.set.Str(key) == "tap" {
		g.touched(surface.Tap, 0, .6)
		return
	}
	if s := g.sound(key); s == nil {
		return
	} else if key == "sound.step" { // step after step: the newest is enough
		g.mix.Try(s)
	} else {
		g.mix.Effect(s)
	}
}

// greets says whether the device may be heard as it starts. After a power cut at night nobody wants to hear that it is
// there again. Without a network it may not know the time yet: then it keeps still, unless it has a battery and does
// not start by itself.
func (g *igor) greets(now time.Time) bool {
	if g.timeless(now) {
		return g.dev.Power != nil
	}
	return !g.set.Night(now)
}

// timeless says that whether it is night depends on the time, and nobody has told the device the time yet.
func (g *igor) timeless(now time.Time) bool {
	by := g.set.Str("night.by")
	return now.Year() < 2026 && g.set.Is("night.on") && by != "always" && by != "dark"
}

// lift is a key on the screen that comes up again.
func (g *igor) lift(after time.Duration) {
	if g.mix == nil {
		return
	}
	s := g.shelf.Release(g.set.Str("sound.let"), g.set.Sound("sound.tap"))
	if s == nil {
		return
	}
	if after > 0 {
		s = append(make([]int16, 2*int(after*hw.Rate/time.Second)), s...)
	}
	g.mix.Effect(s)
}

// intro plays the owner's choice before an announcement, and waits for its end.
func (g *igor) intro() bool {
	if g.set.Str("sound.announce") == "home" {
		return false
	}
	if s := g.sound("sound.announce"); s != nil {
		g.mix.Effect(s)
		time.Sleep(audio.Long(s) + 100*time.Millisecond)
	}
	return true
}

// sounded is told of every setting that changes.
func (g *igor) sounded(k string) {
	if g.shelf == nil {
		return
	}
	switch {
	case k == "voice.mute" && time.Since(g.began) > 20*time.Second: // at the start it only finds out how it is
		if g.set.Is(k) {
			g.chime("sound.mute")
		} else {
			g.chime("sound.unmute")
		}
	case k == "sound.theme":
		go func() {
			for _, d := range g.set.Moments() {
				g.shelf.Sound(g.set.Sound(d.Key))
			}
		}()
	case strings.HasPrefix(k, "sound.") && g.set.Kind(k) != "":
		go g.shelf.Sound(g.set.Sound(k))
	}
}

// linked is told when Home Assistant comes and goes. A moment without it is nothing to speak of.
func (g *igor) linked(up bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.gone.wait != nil {
		g.gone.wait.Stop()
		g.gone.wait = nil
	}
	if up {
		if g.gone.said {
			go g.chime("sound.back")
		}
		g.gone.said = false
	} else if g.id.Paired() && !g.gone.said {
		g.gone.wait = time.AfterFunc(30*time.Second, func() {
			g.mu.Lock()
			g.gone.said = true
			g.mu.Unlock()
			g.chime("sound.lost")
		})
	}
}

// drained is told how full the battery is, and says once when it is nearly empty.
func (g *igor) drained(percent int, plugged bool) {
	low := percent >= 0 && percent < 20 && !plugged
	if low && !g.low {
		g.chime("sound.battery")
	}
	if low || plugged || percent > 25 {
		g.low = low
	}
}

// try plays a sound once, whatever it is for.
func (g *igor) try(id, kind string) error {
	var s []int16
	switch {
	case id == "none" || id == "":
	case kind == settings.Theme:
		s = g.shelf.Taste(id)
	case id == "same" || kind == settings.Release:
		s = g.shelf.Release(id, g.set.Sound("sound.tap"))
	case kind == settings.Press || kind == settings.Notch || kind == settings.Swipe || id == "tap":
		if id == "tap" {
			id = g.set.Sound("sound.tap")
		}
		s = g.shelf.Both(id)
	case id == "home":
		return errors.New("Home Assistant plays that one itself")
	default:
		s = g.shelf.Sound(id)
	}
	if s == nil && id != "none" {
		return errors.New("there is no such sound")
	}
	g.mix.Try(audio.Start(s, 8*time.Second))
	return nil
}

// tunes are the owner's own sounds, for the page.
type tunes struct{ g *igor }

func (t tunes) Own() map[string]string    { return t.g.shelf.Own() }
func (t tunes) Try(id, kind string) error { return t.g.try(id, kind) }

func (t tunes) Learn(id, name string, wav []byte) error {
	err := t.g.shelf.Learn(id, name, wav)
	if err == nil {
		slog.Info("A sound was taken in", "sound", id)
		t.g.offer()
	}
	return err
}

func (t tunes) Forget(id string) error {
	err := t.g.shelf.Forget(id)
	t.g.offer()
	return err
}
