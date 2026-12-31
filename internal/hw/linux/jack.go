package linux

import (
	"log/slog"
	"time"

	"github.com/bruhautomation/openigor/internal/hw"
)

// Jack is a headphone jack that the sound chip has to be told about: what is plugged in there plays instead of the
// speaker.
type Jack struct {
	State     string `yaml:"state"` // a file that is 0 while nothing is plugged in
	Plugged   []Knob `yaml:"plugged"`
	Unplugged []Knob `yaml:"unplugged"`
}

// In says whether something is plugged in.
func (j *Jack) In() bool {
	v, err := number(j.State)
	return err == nil && v != 0
}

// PlugIn gives a speaker its jack, and turns the sound over whenever a plug goes in or out.
func PlugIn(to hw.Speaker, j *Jack) {
	s, ok := to.(*speaker)
	if !ok {
		return
	}
	s.mu.Lock()
	s.jack = j
	s.mu.Unlock()
	go s.watch(j, time.Second, func(k []Knob) { turn(s.vol.Card, k) })
}

func (s *speaker) watch(j *Jack, every time.Duration, turn func([]Knob)) {
	was := false
	for {
		time.Sleep(every)
		in := j.In()
		if in == was {
			continue
		}
		was = in
		slog.Info("The headphone jack", "plugged_in", in)
		s.mu.Lock()
		open := s.p != nil && s.going
		s.mu.Unlock()
		switch {
		case in:
			turn(j.Plugged)
		case open:
			turn(j.Unplugged)
		default: // the amplifier stays off until something plays
			turn(s.before)
		}
	}
}
