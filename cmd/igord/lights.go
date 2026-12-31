package main

import (
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	esphome "github.com/ygelfand/go-esphome-device"
	"github.com/ygelfand/go-esphome-device/api"

	"github.com/bruhautomation/openigor/internal/lights"
	"github.com/bruhautomation/openigor/internal/lights/start"
)

// light sets up the lights of a device that has some.
func (g *igor) light() {
	if g.dev.Ring == nil {
		return
	}
	g.lights = &lights.Lights{Ring: g.dev.Ring, Level: g.hands().Level}
	g.lights.Setup()
	g.lights.Is(g.lit)
	// Later than this it is the program that begins anew, and not the device.
	if on, ok := start.On(); ok && time.Since(on) < start.Longest {
		g.lights.Start(on)
	}
	start.Take()
	go g.lights.Run(g.ctx)
}

// awake says that the device is there for whoever wants something of it. The ring says so, with its sound; on a
// screen that is the splash.
func (g *igor) awake() {
	g.woke.Do(func() {
		go func() {
			// The time comes over the network a moment later than all else, and says whether to be quiet and dim.
			for i := 0; i < 60 && g.shell == nil && g.timeless(time.Now()); i++ {
				time.Sleep(100 * time.Millisecond)
			}
			if g.lights != nil {
				g.lights.Is(g.lit)
				g.lights.Ready()
			}
			on, ok := start.On()
			if !ok || time.Since(on) >= start.Longest { // the program began anew, and not the device
				return
			}
			slog.Info("The device is ready", "after", time.Since(on).Round(100*time.Millisecond))
			if g.shell == nil {
				time.Sleep(time.Duration(start.Sound * float64(time.Second)))
				g.chime("sound.start")
			}
		}()
	})
}

func (g *igor) shine(f func(*lights.State)) {
	if g.lights != nil {
		g.lights.Is(f)
	}
}

// lit is what the settings say of the lights.
func (g *igor) lit(s *lights.State) {
	s.Dress(g.set, time.Now())
	s.Lost = g.away.Load() && g.set.Is("lights.lost")
}

// glow is the lights as a light of Home Assistant's: what they show when nothing happens.
func (g *igor) glow() esphome.Entity {
	var effects []string
	byName, byValue := map[string]string{}, map[string]string{}
	for _, d := range g.set.Defs() {
		if d.Key == "lights.idle" {
			for _, o := range d.Options {
				if o.Value != "off" {
					effects = append(effects, o.Name)
					byName[o.Name], byValue[o.Value] = o.Value, o.Name
				}
			}
		}
	}
	e := &esphome.Light{Base: esphome.Base{ObjectID: "ring_light", Name: "Ring light", Icon: "mdi:circle-outline"},
		SupportedColorModes: []esphome.ColorMode{api.ColorMode_COLOR_MODE_RGB}, Effects: effects}
	show := func() {
		c, _ := g.set.Color("lights.idle_color")
		is := g.set.Str("lights.idle")
		e.Set(esphome.LightState{On: is != "off" && g.set.Is("lights.on"), Brightness: float32(g.set.Num("lights.idle_bright") / 100), ColorMode: api.ColorMode_COLOR_MODE_RGB,
			Red: float32(c[0]) / 255, Green: float32(c[1]) / 255, Blue: float32(c[2]) / 255, Effect: byValue[is]})
	}
	e.OnCommand = func(s esphome.LightState) {
		is := byName[s.Effect]
		if is == "" {
			is = "steady"
		}
		if !s.On {
			is = "off"
		} else {
			hex := func(v float32) int { return int(math.Round(float64(min(max(v, 0), 1)) * 255)) }
			_ = g.set.Set("lights.on", true)
			_ = g.set.Set("lights.idle_bright", float64(s.Brightness)*100)
			_ = g.set.Set("lights.idle_color", fmt.Sprintf("#%02x%02x%02x", hex(s.Red), hex(s.Green), hex(s.Blue)))
		}
		_ = g.set.Set("lights.idle", is)
		show()
	}
	show()
	g.set.Watch(func(k string) {
		if k == "lights.on" || strings.HasPrefix(k, "lights.idle") {
			show()
		}
	})
	return e
}

// lightKey says whether a setting is one that the lights follow.
func lightKey(k string) bool {
	return k == "voice.mute" || strings.HasPrefix(k, "lights.") || strings.HasPrefix(k, "night.")
}
