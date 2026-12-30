// Package sendspin makes the device a speaker of Music Assistant's. Sendspin is its own way to have several
// speakers play the same in step: Music Assistant finds the device on the network, connects to it, and sends
// sound with the moment each piece of it is to be heard.
package sendspin

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/libp2p/zeroconf/v2"

	"github.com/bruhautomation/openigor/internal/lan"
	"github.com/bruhautomation/openigor/internal/third_party/sendspin/secure"
)

const path = "/sendspin"

// Options is what it must know of the device.
type Options struct {
	Name         func() string
	Node         string // the name on the network
	MAC          string
	Maker, Model string
	Version      string
	Addr         string // to listen on
	Keys         string // the file with who the device is to Music Assistant
	Addresses    func() []string

	Level  func() (percent int, muted bool)
	Volume func(percent int)
	Mute   func(on bool)
	Tell   func(State) // something else plays
	Wake   func()      // sound will be needed soon
}

// State is what is shown of the music.
type State struct {
	Connected, Playing, Paused bool
	Title, Artist, Album       string
}

// How long the end of the sound is held back, as between two titles it ends too, and how long what was
// paused is offered to go on.
var (
	between = 2 * time.Second
	waits   = 30 * time.Minute
	again   = 2 * time.Minute // it is said that the device is there, while nobody connects
)

// Player is the device as Music Assistant sees it.
type Player struct {
	Options
	queue

	mu    sync.Mutex
	s     *session
	is    State
	asked string // of Music Assistant, last
	named int    // how many times it said what the title is
	timer *time.Timer
	keys  *secure.Store
	plain map[string]time.Time // servers from before encryption, and until when that is believed

	telling sync.Mutex
}

// New makes it; nothing is open until Run.
func New(o Options) *Player { return &Player{Options: o, plain: map[string]time.Time{}} }

// Delay has the device play later than it is asked to, to go with slower speakers.
func (p *Player) Delay(d time.Duration) { p.later(d) }

// State is what plays.
func (p *Player) State() State { p.mu.Lock(); defer p.mu.Unlock(); return p.is }

// Run lets Music Assistant in until ctx is done.
func (p *Player) Run(ctx context.Context) {
	var all sync.WaitGroup
	defer all.Wait()
	mux := http.NewServeMux()
	mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		all.Add(1)
		defer all.Done()
		p.server(ctx, w, r)
	})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	defer srv.Close()
	for said := false; ctx.Err() == nil; pause(ctx, 5*time.Second) {
		ln, err := net.Listen("tcp", p.Addr)
		if err != nil {
			if !said {
				slog.Error("Music Assistant cannot reach this device", "err", err)
			}
			said = true
			continue
		}
		on, off := context.WithCancel(ctx)
		all.Go(func() { p.advertise(on, ln.Addr().(*net.TCPAddr).Port) })
		all.Go(func() { <-on.Done(); _ = ln.Close() })
		err = srv.Serve(ln)
		off()
		if ctx.Err() == nil {
			slog.Error("Listening for Music Assistant ended", "err", err)
		}
	}
}

func pause(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// advertise says on the network that the device is there, again whenever its address changes. Music Assistant
// gives up a device it could not reach for some minutes until that is said anew, so while it is not
// connected it is.
func (p *Player) advertise(ctx context.Context, port int) {
	var srv io.Closer
	had, last := "", time.Now()
	for ctx.Err() == nil {
		ips := p.Addresses()
		slices.Sort(ips)
		p.mu.Lock()
		if p.s != nil {
			last = time.Now()
		}
		p.mu.Unlock()
		if now := strings.Join(ips, " "); len(ips) > 0 && (now != had || time.Since(last) > again) {
			last = time.Now()
			if srv != nil {
				_ = srv.Close()
			}
			var err error
			if srv, err = announce("_sendspin._tcp", p.Node, port, []string{"path=" + path, "name=" + p.Name()}, ips); err != nil {
				srv = nil
				slog.Warn("Music Assistant could not be told of this device", "err", err)
			} else {
				had = now
			}
		}
		pause(ctx, 3*time.Second)
	}
	if srv != nil {
		_ = srv.Close()
	}
}

type ender struct{ *zeroconf.Server }

func (e ender) Close() error { e.Shutdown(); return nil }

func announce(kind, name string, port int, text, ips []string) (io.Closer, error) {
	if lan.Announce != nil {
		return lan.Announce(kind, name, port, text)
	}
	s, err := zeroconf.RegisterProxy(name, kind, "local.", port, name, ips, text, lan.Links())
	if err != nil {
		return nil, err
	}
	return ender{s}, nil
}

// server is one that connects. There is room for one at a time, unless the one there has gone silent.
func (p *Player) server(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	from, _, _ := net.SplitHostPort(r.RemoteAddr)
	s := &session{p: p, clock: newClock(), level: make(chan struct{}, 1), answers: make(chan [4]int64, burst), over: make(chan struct{})}
	s.more.L = &s.jobMu
	s.heard.Store(micros(time.Now()))
	p.mu.Lock()
	old := p.s
	if old != nil && micros(time.Now())-old.heard.Load() < int64(15*time.Second/time.Microsecond) {
		p.mu.Unlock()
		http.Error(w, "another server is connected", http.StatusConflict)
		return
	}
	p.s = s
	p.mu.Unlock()
	if old != nil {
		old.end()
	}
	defer p.gone(s)
	ws, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer ws.Close()
	ws.SetReadLimit(1 << 20)
	// It ends after the session, which still has a goodbye to send when ctx is done.
	out, off := context.WithCancel(context.WithoutCancel(ctx))
	defer off()
	if s.ws, s.plain, err = p.secured(out, ws, from); err == nil {
		err = s.run(ctx)
		if s.plain && errors.Is(err, errHello) {
			p.believe(from, false)
		}
	}
	if err != nil && ctx.Err() == nil {
		slog.Warn("The connection with Music Assistant ended", "err", err)
	}
}

// Every connection is encrypted, but for servers from before there was encryption: those do not understand
// the first message, and their next connection is a plain one. A server that has spoken encrypted once is
// held to that until it has failed for a day.
const believed = 24 * time.Hour

var errOld = errors.New("the server is from before encryption, so the next connection is without")

func (p *Player) believe(from string, plain bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if delete(p.plain, from); plain {
		p.plain[from] = time.Now().Add(believed)
	}
}

func (p *Player) store() (*secure.Store, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.keys == nil {
		k, err := secure.Open(p.Keys)
		if err != nil {
			return nil, err
		}
		p.keys = k
	}
	return p.keys, nil
}

func (p *Player) secured(ctx context.Context, ws *websocket.Conn, from string) (_ *websocket.Conn, plain bool, err error) {
	keys, err := p.store()
	if err != nil {
		return nil, false, err
	}
	p.mu.Lock()
	old := time.Now().Before(p.plain[from])
	p.mu.Unlock()
	if old && !keys.Paired() {
		return ws, true, nil
	}
	c, err := secure.Handshake(ws, keys)
	if errors.Is(err, secure.ErrNotEncrypted) {
		if errors.Is(err, secure.ErrHungUp) { // or it is only starting anew
			since, spoke := keys.HungUp(from)
			if spoke && (since.IsZero() || time.Since(since) < believed) {
				return nil, false, err
			}
		}
		p.believe(from, true)
		return nil, false, errOld
	}
	if err != nil {
		return nil, false, err
	}
	if err := keys.SpokeEncrypted(from, c.ServerID); err != nil {
		slog.Warn("Music Assistant could not be remembered", "err", err)
	}
	ws, _, err = secure.Bridge(ctx, c, ws, secure.Options{Unpaired: true, MAC: strings.ToLower(p.MAC)})
	return ws, false, err
}

// change changes what is shown, and tells it when that made a difference.
func (p *Player) change(f func(is *State)) {
	p.telling.Lock()
	defer p.telling.Unlock()
	p.mu.Lock()
	was := p.is
	f(&p.is)
	is := p.is
	p.mu.Unlock()
	if is != was && p.Tell != nil {
		p.Tell(is)
	}
}

// after does something later, unless something else is to be done by then. It wants p.mu.
func (p *Player) after(d time.Duration, f func()) {
	if p.timer != nil {
		p.timer.Stop()
	}
	var t *time.Timer
	t = time.AfterFunc(d, func() {
		p.mu.Lock()
		on := p.timer == t
		p.mu.Unlock()
		if on {
			f()
		}
	})
	p.timer = t
}

func (p *Player) calm() {
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
}

// starts and stops are the stream's. Music Assistant knows no pause: it ends the stream and begins another
// at the same place. So what ended without anybody here asking it to is shown as paused.
func (p *Player) starts() {
	p.change(func(is *State) {
		p.calm()
		p.asked = ""
		is.Playing, is.Paused = true, false
	})
	p.Wake()
}

func (p *Player) stops() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.is.Playing {
		p.after(between, p.rests)
	}
}

func (p *Player) rests() {
	p.change(func(is *State) {
		if is.Playing, is.Paused = false, is.Title != "" && p.asked != "stop"; is.Paused {
			p.after(waits, p.forget)
		}
	})
}

func (p *Player) forget() { p.change(func(is *State) { is.Paused = false }) }

func (p *Player) gone(s *session) {
	s.end()
	p.mu.Lock()
	mine := p.s == s
	if mine {
		p.s = nil
	}
	p.mu.Unlock()
	if mine {
		p.close()
		p.change(func(is *State) { p.calm(); *is = State{} })
	}
}

// Changed is to be called when the volume did.
func (p *Player) Changed() {
	p.mu.Lock()
	s := p.s
	p.mu.Unlock()
	if s != nil {
		select {
		case s.level <- struct{}{}:
		default: // it will send the newest anyway
		}
	}
}

// Do asks Music Assistant to play, pause, stop, or go to the next or previous title, and says whether there
// was anybody to ask.
func (p *Player) Do(what string) bool {
	p.mu.Lock()
	s, is := p.s, p.is
	p.mu.Unlock()
	if s == nil || !is.Connected || what != "play" && !is.Playing && !is.Paused {
		return false
	}
	ask := what
	if takes, _ := s.takes.Load().([]string); !slices.Contains(takes, what) {
		if what != "stop" || !slices.Contains(takes, "pause") {
			return false
		}
		ask = "pause"
	}
	if what == "stop" && is.Paused { // it has ended there already
		p.forget()
		return true
	}
	if err := s.send("client/command", map[string]any{"controller": map[string]string{"command": ask}}); err != nil {
		slog.Warn("Music Assistant could not be asked", "what", what, "err", err)
		return true
	}
	p.change(func(is *State) {
		switch p.asked = what; what {
		case "pause":
			is.Playing, is.Paused = false, true
			p.after(waits, p.forget)
		case "stop":
			is.Playing, is.Paused = false, false
			p.calm()
		}
	})
	return true
}
