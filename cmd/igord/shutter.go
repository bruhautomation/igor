package main

import (
	"log/slog"
	"time"
)

// shutter keeps the setting "Microphone off" and a device's own mute button saying the same. The
// button has the last word: where only it can give the microphones back, the setting goes back to off.
func (g *igor) shutter() {
	is, err := g.dev.Shutter.Muted()
	if err != nil {
		slog.Warn("The mute button cannot be read", "err", err)
		return
	}
	set := func(on bool) { _ = g.set.Set("voice.mute", on) }
	// Off stays off over a restart, whichever of the two it was that said so.
	if is {
		set(true)
	} else if g.set.Is("voice.mute") && g.dev.Shutter.Mute(true) == nil {
		is = true
	}
	a := agree{button: is, setting: g.set.Is("voice.mute")}
	tick := time.NewTicker(150 * time.Millisecond)
	defer tick.Stop()
	var calm time.Time // it takes a moment to do as told
	for {
		select {
		case <-g.ctx.Done():
			return
		case <-tick.C:
		}
		now, err := g.dev.Shutter.Muted()
		if err != nil || time.Now().Before(calm) {
			continue
		}
		if to := a.next(now, g.set.Is("voice.mute"), func(on bool) bool {
			err := g.dev.Shutter.Mute(on)
			if err == nil {
				calm = time.Now().Add(1500 * time.Millisecond)
			}
			return err == nil
		}); to != g.set.Is("voice.mute") {
			set(to)
		}
	}
}

// agree is what the button and the setting last said.
type agree struct{ button, setting bool }

// next gives what the setting must be now. cut tells the hardware, and says whether it can be told.
func (a *agree) next(button, setting bool, cut func(on bool) bool) bool {
	switch {
	case button != a.button: // somebody pressed it
		a.button, a.setting = button, button
	case setting != a.setting:
		a.setting = setting
		if setting != a.button {
			if cut(setting) {
				a.button = setting
			} else if a.button {
				a.setting = true // it would only look as if it listened
			} // and the other way, the program stops listening by itself
		}
	}
	return a.setting
}
