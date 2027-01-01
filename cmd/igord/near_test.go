package main

import (
	"math/rand/v2"
	"testing"
	"time"
)

func TestNearness(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	r := rand.New(rand.NewPCG(1, 2))
	c := &nearness{}
	// go on for so long at a level, and say how often it changed its mind and what it ended with
	on := func(level float64, how string, d time.Duration) (turns int, is bool) {
		was := c.is
		for end := now.Add(d); now.Before(end); now = now.Add(150 * time.Millisecond) {
			if is = c.read(level+r.NormFloat64()*7, rises[how], now); is != was {
				turns, was = turns+1, is
			}
		}
		return turns, is
	}
	for i, s := range []struct {
		level float64
		how   string
		d     time.Duration
		turns int
		is    bool
	}{
		{26, "far", time.Hour, 0, false},           // nobody, with the noise of a real one
		{150, "very", 3 * time.Second, 0, false},   // a hand, not close enough
		{26, "close", 3 * time.Second, 0, false},   //
		{150, "close", 3 * time.Second, 1, true},   // the same hand
		{26, "close", 3 * time.Second, 1, false},   // gone
		{90, "far", 3 * time.Second, 1, true},      // from further away
		{26, "far", 3 * time.Second, 1, false},     //
		{400, "very", 3 * time.Second, 1, true},    // right at the glass
		{26, "very", 3 * time.Second, 1, false},    //
		{300, "close", 10 * time.Minute, 2, false}, // a vase was put there: on, then taken as normal
		{420, "close", 3 * time.Second, 1, true},   // a hand in front of the vase
		{300, "close", 3 * time.Second, 1, false},  //
		{26, "close", time.Minute, 0, false},       // the vase is taken away
		{150, "close", 3 * time.Second, 1, true},   // and a hand counts again
	} {
		if turns, is := on(s.level, s.how, s.d); turns != s.turns || is != s.is {
			t.Errorf("step %d: %v after %d changes, not %v after %d (rest %.0f, noise %.1f)", i, is, turns, s.is, s.turns, c.rest, c.noise)
		}
	}
}
