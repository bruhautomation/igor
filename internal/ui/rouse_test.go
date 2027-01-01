package ui

import (
	"context"
	"image"
	"testing"
	"time"

	"github.com/bruhautomation/igor/internal/hw"
	"github.com/bruhautomation/igor/internal/kin"
	"github.com/bruhautomation/igor/internal/voice"
)

// eager is a panel that always takes the next picture, as a real one does.
type eager struct {
	panel
	ready chan bool
}

func (p eager) Show(*image.RGBA, []image.Rectangle, hw.Turn) error { p.ready <- true; return nil }
func (p eager) Ready() <-chan bool                                 { return p.ready }

// A screen that is off draws nothing, and must come back all the same for a call, a timer and an answer. This goes
// through Run, where that is decided.
func TestRoused(t *testing.T) {
	for name, by := range map[string]func(*Shell){
		"a call":    func(s *Shell) { s.Called(kin.CallState{Phase: kin.Talking, With: kin.Peer{Name: "Den"}}) },
		"a timer":   func(s *Shell) { s.Ringing = "Eggs" },
		"an answer": func(s *Shell) { s.Voice = voice.State{Phase: voice.Replying} },
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t, 320, 200)
			s := b.Shell
			s.clock = time.Now
			ready := make(chan bool, 4)
			ready <- true
			s.dev.Screen = eager{panel{320, 200}, ready}
			ctx, stop := context.WithCancel(t.Context())
			over := make(chan bool)
			go func() { s.Run(ctx); close(over) }()
			defer func() { stop(); <-over }()
			s.Post(func(s *Shell) { s.splash = nil; s.Off() })
			time.Sleep(50 * time.Millisecond)
			s.Post(by)
			off := make(chan bool, 1)
			for range 30 {
				time.Sleep(50 * time.Millisecond)
				s.Post(func(s *Shell) { off <- s.sleeping })
				if !<-off {
					return
				}
			}
			t.Error("the screen stayed off")
		})
	}
}
