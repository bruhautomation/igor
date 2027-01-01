package main

import (
	"strings"
	"time"

	esphome "github.com/ygelfand/go-esphome-device"

	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/settings"
	"github.com/bruhautomation/openigor/internal/ui"
	"github.com/bruhautomation/openigor/internal/web"
)

const (
	twice  = 320 * time.Millisecond // between the two presses of a double press
	long   = 550 * time.Millisecond // before a press is a hold
	repeat = 130 * time.Millisecond
)

// presses makes presses, double presses and holds of a button's ups and downs. It only waits where
// there is something to wait for: a button without a double press or a hold acts as it goes down.
type presses struct {
	does func(button, kind string) string
	tell func(button, kind string, again bool)
	is   map[string]*press
}

type press struct {
	down, done, waits bool // it is down; what it does is done; one press waits for a second
	next              time.Time
}

func (p *presses) key(k hw.Key, now time.Time) {
	b := p.is[k.Name]
	if b == nil {
		b = &press{}
		p.is[k.Name] = b
	}
	double, hold := p.does(k.Name, "double") != "nothing", p.does(k.Name, "hold")
	switch {
	case k.Down && !b.down && b.waits:
		*b = press{down: true, done: true}
		p.tell(k.Name, "double", false)
	case k.Down && !b.down:
		*b = press{down: true, next: now.Add(long)}
		if hold == "repeat" || hold == "nothing" && !double {
			p.tell(k.Name, "press", false)
			b.done = hold != "repeat"
		}
	case !k.Down && b.down:
		b.down = false
		if b.done || hold == "repeat" {
			break
		}
		if double {
			b.waits, b.next = true, now.Add(twice)
			break
		}
		p.tell(k.Name, "press", false)
	}
}

// tick does what time brings, and says when to come again; zero when there is nothing to wait for.
func (p *presses) tick(now time.Time) (next time.Time) {
	for name, b := range p.is {
		if (b.waits || b.down && !b.done) && !now.Before(b.next) {
			switch {
			case b.waits:
				b.waits = false
				p.tell(name, "press", false)
			case p.does(name, "hold") == "repeat":
				b.next = now.Add(repeat)
				p.tell(name, "press", true)
			default:
				b.done = true
				if p.does(name, "hold") != "nothing" {
					p.tell(name, "hold", false)
				} else {
					b.done = false // it is still a press, when it comes up
					b.next = now.Add(time.Hour)
				}
			}
		}
		if (b.waits || b.down && !b.done) && (next.IsZero() || b.next.Before(next)) {
			next = b.next
		}
	}
	return next
}

// buttons listens to them for as long as the program runs.
func (g *igor) buttons(events map[string]*esphome.Event) {
	p := &presses{is: map[string]*press{}, does: func(b, kind string) string {
		rests := ""
		if g.shell != nil {
			rests = g.shell.Rests()
		}
		return g.set.ButtonDoes(b, kind, rests)
	}}
	hushed := map[string]bool{}
	p.tell = func(b, kind string, again bool) {
		if hushed[b] {
			return
		}
		if e := events[b]; e != nil && !again {
			e.Trigger(kind)
		}
		g.act(p.does(b, kind))
	}
	timer := time.NewTimer(time.Hour)
	held := map[string]*time.Timer{}
	for {
		select {
		case <-g.ctx.Done():
			return
		case k := <-g.dev.Keys:
			if t := held[k.Name]; t != nil {
				t.Stop()
				delete(held, k.Name)
			}
			if k.Down && g.web.Press != nil && g.web.Press.Waiting() { // it was asked whose it is; held long enough, that is the answer
				hushed[k.Name] = true
				held[k.Name] = time.AfterFunc(web.Held, func() {
					if g.web.Press.Pressed() {
						_ = g.forget()
					}
				})
				continue
			}
			// While something rings, any button is the one that stops it.
			if k.Down {
				if hushed[k.Name] = g.ringing.Load(); hushed[k.Name] {
					g.quiet()
				}
			}
			p.key(k, time.Now())
		case <-timer.C:
		}
		if next := p.tick(time.Now()); !next.IsZero() {
			timer.Reset(max(time.Until(next), 0))
		} else {
			timer.Reset(time.Hour)
		}
	}
}

// buttonEvents tells Home Assistant of every button, for automations.
func (g *igor) buttonEvents() (map[string]*esphome.Event, []esphome.Entity) {
	by := map[string]*esphome.Event{}
	var all []esphome.Entity
	for _, b := range g.dev.Buttons {
		e := &esphome.Event{Base: esphome.Base{ObjectID: "button_" + strings.ReplaceAll(b, "-", "_"), Name: settings.ButtonName(b) + " button", Icon: "mdi:gesture-tap-button"}, DeviceClass: "button", Types: []string{"press", "double", "hold"}}
		by[b] = e
		all = append(all, e)
	}
	return by, all
}

// act does what a swipe, a button or a movement asks for. With a screen, the screen comes first.
func (g *igor) act(what string) {
	if g.shell != nil {
		g.post(func(s *ui.Shell) { s.Act(what) })
		return
	}
	g.actOn(what)
}

// actOn does what needs no screen.
func (g *igor) actOn(what string) {
	switch what {
	case "intercom":
		if !g.inCall() {
			go g.call("call", g.set.Str("intercom.to"))
		}
	case "broadcast":
		if !g.inCall() {
			go g.call("everyone", "")
		}
	case "talk":
		if g.ears != nil && !g.inCall() {
			g.ears.Talk()
		}
	case "mute":
		_ = g.set.Set("voice.mute", !g.set.Is("voice.mute"))
	case "volume-up", "volume-down":
		_ = g.set.Set("sound.level", g.set.Nudge(g.set.Num("sound.level"), 5, what == "volume-up"))
		g.chime("sound.step")
	case "play":
		g.mu.Lock()
		to := "pause"
		if g.music.paused {
			to = "play"
		}
		g.mu.Unlock()
		go g.command(to)
	case "stop":
		go func() {
			g.quiet()
			g.command("stop")
			if g.ears != nil {
				g.ears.Cancel()
			}
		}()
	case "restart":
		g.restart()
	}
}

// moves acts when the device is laid on its face, or picked up after it lay still.
func (g *igor) moves() {
	t := time.NewTicker(300 * time.Millisecond)
	defer t.Stop()
	down, flat := 0, 0
	for {
		select {
		case <-g.ctx.Done():
			return
		case <-t.C:
		}
		onFace, onLift := g.set.Str("motion.down"), g.set.Str("motion.lift")
		if onFace == "nothing" && onLift == "nothing" {
			down, flat = 0, 0
			continue
		}
		z, ok := g.dev.Motion.Facing()
		if !ok {
			continue
		}
		if z < -.8 {
			if down++; down == 3 {
				g.act(onFace)
			}
		} else {
			down = 0
		}
		if z > .93 || z < -.93 {
			flat++
			continue
		}
		if flat > 10 && z < .85 && z > -.85 {
			g.act(onLift)
			flat = 0
		} else if z < .85 && z > -.85 {
			flat = 0
		}
	}
}
