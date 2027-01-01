package ui

import (
	_ "embed"
	"encoding/json"
	"log/slog"

	"github.com/bruhautomation/igor/internal/cast"
)

//go:embed demo.json
var demoRoom []byte

// Demo fills the screen with a made-up house, for a first look without Home Assistant: its weather, its
// calendar and a kitchen's panel. What is touched there moves, and nothing hears of it.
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
		s.From("demo")
		s.Said(m)
	}
	t, half := s.clockText()
	s.Said(cast.Said{Clock: t, Half: &half, Date: s.time().Format("Monday, January 2")})
}
