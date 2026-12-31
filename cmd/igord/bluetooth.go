package main

import (
	"cmp"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"sync"
	"time"

	esphome "github.com/ygelfand/go-esphome-device"

	"github.com/bruhautomation/openigor/internal/audio"
	"github.com/bruhautomation/openigor/internal/bt"
	"github.com/bruhautomation/openigor/internal/ha"
	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/ui"
)

// radio is the device's Bluetooth.
type radio struct {
	mu    sync.Mutex
	news  chan struct{}
	proxy *ha.Proxy
	host  *bt.Host
	why   error
	near  map[bt.Addr]heardOf
	hears bool

	loose audio.Loose // what a phone plays
	air   *bt.Air     // nil while no phone may
	till  time.Time   // new phones can find it until then
	song  struct {
		from, title, artist string
		plays               bool
		held                time.Time // when it was paused
	}
}

type heardOf struct {
	at     time.Time
	signal int
}

// How often it listens and for how long. The same radio, or at least the same antenna, does the Wi-Fi.
const (
	listenEvery = 300 * time.Millisecond
	listenLong  = 60 * time.Millisecond
)

func (r *radio) changed() {
	if r.news == nil {
		return
	}
	select {
	case r.news <- struct{}{}:
	default:
	}
}

// bluetooth starts the radio, and starts it again when it goes.
func (g *igor) bluetooth(state string) {
	if g.dev.Bluetooth == nil {
		return
	}
	r := &g.radio
	r.news, r.near = make(chan struct{}, 1), map[bt.Addr]heardOf{}
	r.proxy = &ha.Proxy{Want: func(bool, bool) { r.changed() }}
	g.house.Radio = r.proxy
	if g.mix != nil {
		g.mix.Timed(&r.loose)
	}
	for _, k := range []string{"bluetooth.pair", "bluetooth.forget"} { // these are for the moment
		if g.set.Is(k) {
			_ = g.set.Set(k, false)
		}
	}
	go g.waves(bt.Kept(state))
}

func (g *igor) waves(keys bt.Keys) {
	r, lent := &g.radio, g.set.Is("bluetooth.lend")
	for wait := 2 * time.Second; g.ctx.Err() == nil; {
		if now := g.set.Is("bluetooth.lend"); now != lent {
			lent = now
			g.house.Lend(now)
		}
		if !lent && !g.plays() {
			r.have(nil, nil)
			select {
			case <-r.news:
			case <-g.ctx.Done():
			}
			continue
		}
		h, err := g.tune(keys)
		if err != nil {
			if r.have(nil, err) {
				slog.Warn("Bluetooth does not start", "err", err)
			}
			select {
			case <-time.After(wait):
			case <-g.ctx.Done():
			}
			wait = min(wait*2, 2*time.Minute)
			continue
		}
		wait = 2 * time.Second
		r.have(h, nil)
		slog.Info("Bluetooth is on", "address", h.Addr, "sound", h.Classic)
		g.serve(h, lent)
		r.mu.Lock()
		r.air = nil
		r.mu.Unlock()
		_ = h.Close()
		if err := h.Why(); err != bt.ErrClosed {
			slog.Warn("Bluetooth ended", "err", err)
		}
	}
}

// plays says whether phones may play here.
func (g *igor) plays() bool { return g.mix != nil && g.set.Is("bluetooth.play") }

func (g *igor) tune(keys bt.Keys) (*bt.Host, error) {
	line, err := g.dev.Bluetooth.Open()
	if err != nil {
		return nil, err
	}
	own, _ := bt.ParseAddr(g.dev.Bluetooth.Address)
	return bt.Open(line, own, keys, slog.Default().With("part", "bluetooth"))
}

// serve is the time the radio is on. It ends when what the radio is for changes.
func (g *igor) serve(h *bt.Host, lent bool) {
	r := &g.radio
	var hears, asks bool
	var air *bt.Air
	name := ""
	clock := time.NewTicker(time.Second)
	defer clock.Stop()
	defer func() {
		if air != nil {
			air.Stop()
		}
	}()
	for {
		if g.set.Is("bluetooth.lend") != lent || !lent && !g.plays() {
			return
		}
		if hear, ask := r.proxy.Wants(); lent && (hear != hears || ask != asks) {
			var err error
			if hear {
				err = h.Listen(ask, listenEvery, listenLong, g.heardBy)
			} else {
				err = h.Deaf()
			}
			if err != nil {
				slog.Warn("Bluetooth does not listen", "err", err)
				return
			}
			hears, asks = hear, ask
			r.mu.Lock()
			r.hears = hear
			r.mu.Unlock()
		}
		if want := g.plays() && h.Classic; want != (air != nil) || air != nil && name != g.set.Str("device.name") {
			if air != nil {
				air.Stop()
				air = nil
			}
			if want {
				name = g.set.Str("device.name")
				var err error
				if air, err = h.Play(g.guest(name), g.set.Num("sound.level")/100); err != nil {
					slog.Warn("Phones cannot play here", "err", err)
					return
				}
			}
			r.mu.Lock()
			r.air = air
			r.mu.Unlock()
		}
		g.pairs(air)
		select {
		case <-r.news:
		case <-clock.C:
		case <-h.Done():
			return
		case <-g.ctx.Done():
			return
		}
	}
}

// pairs looks after the time in which new phones can find this device.
func (g *igor) pairs(air *bt.Air) {
	r := &g.radio
	var phones []bt.Phone
	if air != nil {
		phones = air.Phones()
	}
	if r.gone(phones) {
		g.playing()
	}
	if g.set.Is("bluetooth.forget") {
		if air != nil {
			for _, p := range air.Phones() {
				air.Forget(p.Addr)
			}
		}
		_ = g.set.Set("bluetooth.forget", false)
	}
	r.mu.Lock()
	till := r.till
	r.mu.Unlock()
	set := func(t time.Time) { r.mu.Lock(); r.till = t; r.mu.Unlock() }
	switch want := g.set.Is("bluetooth.pair"); {
	case want && air == nil:
		_ = g.set.Set("bluetooth.pair", false)
	case want && till.IsZero():
		set(time.Now().Add(3 * time.Minute))
		if err := air.Visible(true); err != nil {
			slog.Warn("New phones cannot find this device", "err", err)
		}
		g.post(func(s *ui.Shell) {
			s.Say("info", "Choose "+g.set.Str("device.name")+" in your phone's Bluetooth settings")
		})
	case want && !air.Shows(): // one came
		set(time.Time{})
		_ = g.set.Set("bluetooth.pair", false)
		g.post(func(s *ui.Shell) { s.Say("check", "The phone is paired") })
	case want && time.Now().After(till):
		_ = g.set.Set("bluetooth.pair", false)
	case !want && !till.IsZero():
		set(time.Time{})
		if air != nil {
			_ = air.Visible(false)
		}
	}
}

// gone ends what was paused once no phone is there any more to go on with it, and says whether it did.
func (r *radio) gone(phones []bt.Phone) bool {
	for _, p := range phones {
		if p.Here {
			return false
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.song.plays || r.song.held.IsZero() {
		return false
	}
	r.song.held = time.Time{}
	return true
}

// guest is this device as phones find it.
func (g *igor) guest(name string) bt.Speaker {
	r := &g.radio
	return bt.Speaker{Name: name, Late: r.loose.Late() + 80*time.Millisecond, News: r.changed, Sound: r.loose.Put,
		Begin: func(from string) {
			r.mu.Lock()
			if r.song.from != from {
				r.song.title, r.song.artist = "", ""
			}
			r.song.from, r.song.plays, r.song.held = from, true, time.Time{}
			r.mu.Unlock()
			slog.Info("A phone plays")
			g.mix.StopMusic()
			if g.far != nil && g.far.State().Playing {
				g.far.Do("pause")
			}
			r.loose.Begin()
			g.mix.Wake()
			g.playing()
		},
		End: func() {
			r.loose.End()
			now := time.Now()
			r.mu.Lock()
			r.song.plays, r.song.held = false, now
			r.mu.Unlock()
			g.playing()
			time.AfterFunc(10*time.Minute, func() { // nobody goes on: it is over
				r.mu.Lock()
				over := r.song.held.Equal(now)
				if over {
					r.song.held = time.Time{}
				}
				r.mu.Unlock()
				if over {
					g.playing()
				}
			})
		},
		Track: func(title, artist string) {
			r.mu.Lock()
			r.song.title, r.song.artist = title, artist
			r.mu.Unlock()
			g.playing()
		},
		Level: func(v float64) { _ = g.set.Set("sound.level", math.Round(v*100)) },
	}
}

func (r *radio) level(v float64) {
	r.mu.Lock()
	a := r.air
	r.mu.Unlock()
	if a != nil {
		go a.Level(v)
	}
}

// phone shows what a phone plays, and says whether that is what is to be shown.
func (g *igor) phone() bool {
	r := &g.radio
	r.mu.Lock()
	s := r.song
	r.mu.Unlock()
	if !s.plays && (s.held.IsZero() || g.far != nil && g.far.State().Playing) {
		return false
	}
	if music, _ := g.mix.Has(); music {
		return false
	}
	title := s.title
	if title != "" && s.artist != "" {
		title += " · " + s.artist
	}
	if title == "" {
		title = s.from
	}
	g.mu.Lock()
	g.music.paused = !s.plays
	g.mu.Unlock()
	g.player.SetState(map[bool]esphome.MediaPlayerState{true: esphome.MediaPlayerPlaying, false: esphome.MediaPlayerPaused}[s.plays])
	g.post(func(u *ui.Shell) { u.Media = ui.Media{Playing: s.plays, Paused: !s.plays, Title: title} })
	return true
}

// press hands play, pause and stop to the phone when it is its music that is meant.
func (g *igor) press(what string) bool {
	r := &g.radio
	r.mu.Lock()
	a, s := r.air, r.song
	r.mu.Unlock()
	if a == nil || !s.plays && s.held.IsZero() {
		return false
	}
	if music, _ := g.mix.Has(); music || !s.plays && g.far != nil && g.far.State().Playing {
		return false
	}
	if what == "play" {
		return a.Press(bt.Resume)
	}
	return a.Press(bt.Pause)
}

func (g *igor) heardBy(p bt.Report) {
	r := &g.radio
	r.mu.Lock()
	if _, ok := r.near[p.Addr]; !ok && len(r.near) > 500 {
		clear(r.near)
	}
	r.near[p.Addr] = heardOf{time.Now(), p.Signal}
	r.mu.Unlock()
	r.proxy.Heard(p)
}

// have notes how the radio is, and says whether that is news.
func (r *radio) have(h *bt.Host, why error) bool {
	r.mu.Lock()
	news := r.host != h || (why == nil) != (r.why == nil)
	r.host, r.why, r.hears = h, why, false
	r.mu.Unlock()
	r.proxy.Have(h, why != nil)
	return news
}

// sense is what the page of the sensors says.
func (r *radio) sense() hw.Sense {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := hw.Sense{ID: "bluetooth", Name: "Bluetooth"}
	switch {
	case r.host == nil && r.why != nil:
		s.Say, s.More = "Does not start", r.why.Error()
	case r.host == nil:
		s.Say = "Off"
	case !r.hears:
		s.Say = "On"
	default:
		n := 0
		for a, v := range r.near {
			if time.Since(v.at) > time.Minute {
				delete(r.near, a)
				continue
			}
			n++
		}
		s.Value, s.Unit = float64(n), "devices"
		s.Say, s.More = fmt.Sprintf("%d nearby", n), "How many Bluetooth devices it heard in the last minute"
	}
	if r.air != nil {
		var names []string
		for _, p := range r.air.Phones() {
			if n := cmp.Or(p.Name, "a phone"); p.Here {
				names = append(names, n+" (connected)")
			} else {
				names = append(names, n)
			}
		}
		if len(names) > 0 {
			s.More = strings.TrimPrefix(s.More+". Paired: "+strings.Join(names, ", "), ". ")
		}
	}
	return s
}
