package main

import (
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/hw"
)

func TestCare(t *testing.T) {
	w := wish{limit: 80, again: 60, warm: 38}
	c, at := &care{}, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, s := range []struct {
		percent int
		celsius float64
		plugged bool
		change  func()
		pause   bool
		done    bool
	}{
		{70, 25, true, nil, false, false},  // below the limit: on it goes
		{80, 25, true, nil, true, false},   // there
		{66, 25, true, nil, true, false},   // rests until it is low enough
		{60, 25, true, nil, false, false},  // and charges again
		{70, 38, true, nil, true, false},   // too warm
		{70, 37, true, nil, true, false},   // still
		{70, 36, true, nil, false, false},  // cool again
		{85, 25, true, nil, true, false},   // rests
		{75, 25, false, nil, false, false}, // unplugged
		{75, 25, true, nil, false, false},  // plugged in again: up to the limit
		{85, 25, true, func() { w.once = true }, false, false},
		{99, 25, true, nil, false, false},
		{99, 25, true, func() { at = at.Add(time.Hour) }, false, true}, // filled up
		{99, 25, true, func() { w.once = false }, true, false},
		{99, 25, true, func() { w.full = true }, false, false},
		{99, 41, true, nil, true, false},                                                   // never while warm
		{-1, 25, true, func() { w.full = false }, false, false},                            // it cannot be told: charge
		{58, 25, true, func() { w.limit, w.again = 50, 90; c.rests = false }, true, false}, // the two the wrong way round
		{44, 25, true, nil, false, false},
	} {
		if s.change != nil {
			s.change()
		}
		pause, done, line := c.decide(hw.Battery{Percent: s.percent, Celsius: s.celsius, Plugged: s.plugged}, w, at)
		if pause != s.pause || done != s.done || line == "" {
			t.Errorf("step %d: pause %v done %v (%s), want %v %v", i, pause, done, line, s.pause, s.done)
		}
	}
}
