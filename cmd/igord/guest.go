package main

import (
	"log/slog"
	"os"
	"strings"
	"time"
)

// guest is for a device that keeps its own system: the app there is told the settings that are its business,
// and this program does not outlive it.
func (g *igor) guest() {
	if g.dev.Host == nil {
		return
	}
	for _, d := range g.set.Defs() {
		g.guestSet(d.Key)
	}
	go func() {
		select {
		case <-g.ctx.Done():
		case <-g.dev.Host.Gone():
			_ = g.set.Save()
			g.stop()
			time.AfterFunc(2*time.Second, func() { os.Exit(0) })
		}
	}()
}

func (g *igor) guestSet(k string) {
	if g.dev.Host == nil || !strings.HasPrefix(k, "app.") {
		return
	}
	if err := g.dev.Host.Ask(k, g.set.Get(k)); err != nil {
		slog.Warn("The app did not take a setting", "setting", k, "err", err)
	}
}
