package ui

import (
	_ "embed"
	"encoding/json"
	"image"
	"log/slog"
	"math"
	"strings"

	"github.com/bruhautomation/igor/internal/cast"
	"github.com/bruhautomation/igor/internal/paint"
	"github.com/bruhautomation/igor/internal/surface"
)

//go:embed demo.json
var demoRoom []byte

// Demo fills the screen with a made-up house, for a first look without Home Assistant: its weather, its
// calendar, and a living room and a kitchen, which are gallery/panels/calm. What is touched there moves, and
// nothing hears of it.
func (s *Shell) Demo() {
	s.House = true
	if s.from != "demo" {
		var m cast.Said
		if err := json.Unmarshal(demoRoom, &m); err != nil {
			slog.Error("No demo", "err", err)
			return
		}
		up := true
		m.Up, m.House = &up, &up
		s.Weather, s.Agenda = sampleWeather(s.time()), sampleAgenda(s.time())
		m.Charts = map[string]surface.Chart{"weather1": s.demoSky()}
		s.From("demo")
		s.Said(m)
		cover := demoCover(400)
		for id := range m.States {
			if strings.HasPrefix(id, "media_player.") {
				s.Said(cast.Said{Frame: &cast.Frame{Camera: id, Image: cover}})
			}
		}
	}
	t, half := s.clockText()
	s.Said(cast.Said{Clock: t, Half: &half, Date: s.time().Format("Monday, January 2")})
}

// demoSky is the made-up weather, for the panel.
func (s *Shell) demoSky() surface.Chart {
	c := surface.Chart{Now: &surface.Sky{T: s.Weather.Temp, Icon: s.Weather.Sky, Says: "Partly cloudy"}}
	for i, d := range s.Weather.Days {
		name := d.At.Format("Mon")
		if i == 0 {
			name = "Today"
		}
		c.Days = append(c.Days, surface.Day{Name: name, High: math.Round(d.High), Low: math.Round(d.Low), Icon: d.Sky})
	}
	return c
}

// demoCover is the picture of what plays: a low sun behind hills.
func demoCover(size int) *image.RGBA {
	c, z := paint.New(size, size), float32(size)
	c.Fade(c.Rect, paint.Hex(0x1b2a4e), paint.Hex(0xff9e6b))
	c.Glow(z*.5, z*.47, z*.42, paint.Hex(0xffe3b3).At(.5))
	c.Disc(z*.5, z*.47, z*.11, paint.Hex(0xffe3b3))
	for k, hill := range []uint32{0xa5586b, 0x6d3f63, 0x3d2a4f, 0x1a1630} {
		for x := range size {
			t := float64(x)/float64(size)*4 + float64(k)*1.7
			y := float64(size) * (.56 + .105*float64(k) - .045*math.Sin(t) - .015*math.Sin(t*2.7))
			c.Fill(image.Rect(x, int(y), x+1, size), paint.Hex(hill))
		}
	}
	return c.RGBA
}
