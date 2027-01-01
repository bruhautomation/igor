package main

import (
	"math"
	"time"

	"github.com/bruhautomation/openigor/internal/ui"
)

// rises are how far the reading has to go up before something counts as close.
var rises = map[string]float64{"very": 300, "close": 80, "far": 30}

// nearness tells from a sensor's bare numbers whether something is close. What it reads with nothing there
// differs from unit to unit and wanders with the warmth, so it learns that by itself.
type nearness struct {
	last  [3]float64
	n     int
	rest  float64 // with nothing there
	noise float64 // how far it strays from that by itself
	is    bool
	since time.Time
}

func (c *nearness) read(v, rise float64, now time.Time) bool {
	c.last[c.n%len(c.last)] = v
	c.n++
	if c.n <= 10 { // the first second and a half
		c.rest += (v - c.rest) / float64(c.n)
		c.noise = max(c.noise, math.Abs(v-c.rest)/2)
		return false
	}
	v = (c.last[0] + c.last[1] + c.last[2]) / 3
	rise = max(rise, 6*c.noise)
	switch {
	case c.is && now.Sub(c.since) > 2*time.Minute: // somebody put something there
		c.is, c.rest = false, v
	case c.is:
		c.is = v > c.rest+.6*rise
	case v > c.rest+rise:
		c.is, c.since = true, now
	default:
		c.noise += (min(math.Abs(v-c.rest), 2*c.noise+3) - c.noise) * .005 // a hand further away is no noise
		if v < c.rest {                                                    // what was there at the start has gone
			c.rest += (v - c.rest) * .03
		} else {
			c.rest += (v - c.rest) * .005
		}
	}
	return c.is
}

// nearby watches for something in front of the screen.
func (g *igor) nearby() {
	c, was := &nearness{}, false
	for {
		wait := 150 * time.Millisecond
		if v, ok := g.dev.Near(); !ok {
			wait = 5 * time.Second
		} else if is := c.read(v, rises[g.set.Str("near.how")], time.Now()); is != was {
			was = is
			g.close.Store(is)
			g.near.Set(is)
			g.num["proximity"].Set(float32(v))
			if is {
				g.post((*ui.Shell).Near)
			}
		}
		select {
		case <-g.ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}
