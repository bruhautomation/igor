package main

import "github.com/bruhautomation/openigor/internal/lights"

var colors = map[string][3]uint8{"green": {40, 255, 150}, "blue": {60, 130, 255}, "amber": {255, 140, 30}, "violet": {170, 90, 255}, "white": {255, 235, 215}}

// light sets up the lights of a device that has some.
func (g *igor) light() {
	if g.dev.Ring == nil {
		return
	}
	g.lights = &lights.Lights{Ring: g.dev.Ring, Level: g.hands().Level}
	g.lights.Setup()
	g.lights.Is(g.lit)
	go g.lights.Run(g.ctx)
}

func (g *igor) shine(f func(*lights.State)) {
	if g.lights != nil {
		g.lights.Is(f)
	}
}

// lit is what the settings say of the lights.
func (g *igor) lit(s *lights.State) {
	s.Muted, s.Color, s.Bright = g.set.Is("voice.mute"), colors[g.set.Str("lights.color")], 0
	if g.set.Is("lights.on") {
		s.Bright = g.set.Num("lights.bright") / 100
	}
}
