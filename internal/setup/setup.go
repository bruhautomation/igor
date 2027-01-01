// Package setup brings a device into a Wi-Fi network from a phone, and takes it back to how it came. A device that
// starts and finds no network it knows opens one of its own; whoever joins that gets a page to choose the real one.
//
// It runs as root, beside the program: igord only shows what State says and hands the page on.
package setup

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// What it is doing. Off is everything else.
const (
	Off     = ""
	Open    = "open"    // its own network is there
	Joining = "joining" // it tries what somebody chose
	Looking = "looking" // it tries the networks it knows once more
)

// State is what the rest of the device is told, in a file.
type State struct {
	Phase   string `json:"phase"`
	Network string `json:"network,omitempty"` // its own
	Page    string `json:"page,omitempty"`    // where the page is, for a phone that does not open it by itself
	To      string `json:"to,omitempty"`      // the one it joins
	Trouble string `json:"trouble,omitempty"` // why the last try did not work
	Known   bool   `json:"known,omitempty"`   // it has been in a network before
	Reset   int    `json:"reset,omitempty"`   // seconds until everything is erased, while the buttons are held
	Erasing bool   `json:"erasing,omitempty"`
	Waits   bool   `json:"waits,omitempty"` // it was asked to leave, and first sees an update through
	Power   bool   `json:"power,omitempty"` // it can be asked to start the device again, or to switch it off
	Looks   bool   `json:"looks,omitempty"` // and to look for networks once more
	Wifi    bool   `json:"wifi,omitempty"`  // it can be asked for another network while it is in one
}

// Dir is where the state and the page are.
const Dir = "/run/igor-setup"

// Read is the state in dir, and whether there is anybody who keeps it.
func Read(dir string) (s State, ok bool) {
	b, err := os.ReadFile(filepath.Join(dir, "state.json"))
	return s, err == nil && json.Unmarshal(b, &s) == nil
}

// Radio is the device's Wi-Fi.
type Radio interface {
	Scan() []Network
	Open(name string) error // its own network, instead of being in another
	Close()                 // and back to looking for those it knows
	Address() string        // in a network that is not its own, or ""
	Phones() int            // how many are in its own
	Known() bool            // whether there are networks to look for
	Try(Choice)             // the next Close looks for this one only
	Keep() error            // what was tried is one it knows now
	Drop()                  // it is not
	Why() string            // what the radio says about a try that did not work
	Refused() bool          // the password was wrong: more waiting changes nothing
	Link() Link             // the network it is in
	Again()                 // leaves it, and looks for what it knows or what Try said
	Nearer() string         // where the same network is clearly stronger, or ""
	Move(to string) bool    // goes there
	Answers() bool          // whether the router is reached
}

// Times are how long it waits for what.
type Times struct {
	First time.Duration // for a known network after the start: a router takes longer to start than a device
	Join  time.Duration // for one that was just chosen
	Again time.Duration // without a phone, before it looks for the known ones again
	Look  time.Duration // for how long it does
	Step  time.Duration
}

// Usual are the times on a device.
var Usual = Times{First: 3 * time.Minute, Join: 50 * time.Second, Again: 5 * time.Minute, Look: 75 * time.Second, Step: time.Second}

// What the program can ask for, with a file.
const (
	AskErase   = "erase"
	AskRestart = "restart"
	AskOff     = "off"
)

// Setup is the whole of it.
type Setup struct {
	Dir   string
	Name  func() string // what its own network is called
	Page  string        // the address of the page
	Radio Radio
	Times Times

	mu    sync.Mutex
	is    State
	near  []Network
	here  time.Time // when somebody last looked at the networks
	asked chan Choice
	again chan struct{}

	radio sync.Mutex // held by whoever does something with it while it is in a network
	taken bool       // its own network is there, or about to be
	wifi  Wifi       // what the settings are told
}

// Is changes what everybody is told.
func (s *Setup) Is(f func(*State)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	was := s.is
	f(&s.is)
	if s.is == was {
		return
	}
	s.write()
}

func (s *Setup) write() {
	b, _ := json.Marshal(s.is)
	to := filepath.Join(s.Dir, "state.json")
	if err := os.WriteFile(to+".new", b, 0o644); err != nil || os.Rename(to+".new", to) != nil {
		slog.Warn("What the setup does could not be told", "err", err)
	}
}

// Now is what it does, and the networks it has seen.
func (s *Setup) Now() (State, []Network) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.is, s.near
}

// Begin makes it ready; Run does it.
func (s *Setup) Begin() error {
	s.asked, s.again, s.is.Power, s.is.Wifi = make(chan Choice, 1), make(chan struct{}, 1), true, true
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	s.write()
	return nil
}

// Join is somebody's choice. It answers at once: the network the answer travels through goes away for it.
func (s *Setup) Join(c Choice) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.is.Phase != Open {
		return false
	}
	select {
	case s.asked <- c:
		return true
	default:
		return false
	}
}

// Look has it see which networks there are now. Like Join, it answers before it does it.
func (s *Setup) Look() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.is.Phase != Open {
		return false
	}
	select {
	case s.again <- struct{}{}:
	default: // it is about to
	}
	return true
}

// arrives waits for an address.
func (s *Setup) arrives(ctx context.Context, most time.Duration) bool {
	for end := time.Now().Add(most); time.Now().Before(end); {
		if s.Radio.Address() != "" {
			return true
		}
		// A weak radio is refused too now and then, so it gets some tries.
		if most == s.Times.Join && time.Until(end) < most*3/5 && s.Radio.Refused() {
			return false
		}
		if !pause(ctx, s.Times.Step) {
			return false
		}
	}
	return s.Radio.Address() != ""
}

func pause(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// Run returns once the device is in a network. Losing that later opens nothing: a router that is off for an hour is
// no reason to let strangers choose another.
func (s *Setup) Run(ctx context.Context) {
	known := s.Radio.Known()
	if known && s.arrives(ctx, s.Times.First) {
		return
	}
	if !s.takes(ctx) { // somebody was faster, in the settings
		return
	}
	trouble := ""
	for ctx.Err() == nil {
		near := s.Radio.Scan()
		name := s.Name()
		if err := s.Radio.Open(name); err != nil {
			slog.Warn("The device could not open a network", "err", err)
			s.Radio.Close()
			if known && s.arrives(ctx, s.Times.Look) || !pause(ctx, 10*s.Times.Step) {
				break
			}
			continue
		}
		s.mu.Lock()
		if len(near) > 0 {
			s.near = near
		}
		s.mu.Unlock()
		s.Is(func(is *State) {
			is.Phase, is.Network, is.Page, is.To, is.Trouble, is.Known, is.Looks = Open, name, s.Page, "", trouble, known, true
		})
		c, next := s.waits(ctx, known)
		if next == anew {
			trouble = ""
			s.Is(func(is *State) { is.Phase, is.Trouble = Looking, "" })
			pause(ctx, s.Times.Step)
			s.Radio.Close()
			continue
		}
		if next == back {
			s.Is(func(is *State) { is.Phase = Looking })
			s.Radio.Close()
			if s.arrives(ctx, s.Times.Look) {
				break
			}
			continue
		}
		s.Is(func(is *State) { is.Phase, is.To, is.Trouble = Joining, c.Name, "" })
		pause(ctx, 3*s.Times.Step) // the phone shall get its answer
		s.Radio.Try(c)
		s.Radio.Close()
		if s.arrives(ctx, s.Times.Join) {
			if err := s.Radio.Keep(); err != nil {
				slog.Error("The network could not be saved", "err", err)
			}
			break
		}
		if trouble = s.Radio.Why(); trouble == "" {
			trouble = "“" + c.Name + "” could not be joined."
		}
		s.Radio.Drop()
	}
	s.Is(func(is *State) { *is = State{Reset: is.Reset, Erasing: is.Erasing, Power: is.Power, Wifi: is.Wifi} })
	s.mu.Lock()
	s.taken = false
	s.mu.Unlock()
}

// What comes after its own network was there.
type next int

const (
	back   next = iota // the networks it knows are tried once more
	chosen             // somebody chose one
	anew               // somebody wants to see which there are now
)

// waits is while its own network is there: for somebody's choice, or until it is time to look for the known ones.
func (s *Setup) waits(ctx context.Context, known bool) (Choice, next) {
	select {
	case <-s.again: // asked for while it was looking already
	default:
	}
	alone := time.Now()
	for {
		select {
		case <-ctx.Done():
			return Choice{}, back
		case c := <-s.asked:
			return c, chosen
		case <-s.again:
			return Choice{}, anew
		case <-time.After(5 * s.Times.Step):
			if s.Radio.Phones() > 0 {
				alone = time.Now()
			}
			s.mu.Lock()
			if s.here.After(alone) { // somebody stands before its screen
				alone = s.here
			}
			s.mu.Unlock()
			if known && time.Since(alone) >= s.Times.Again {
				return Choice{}, back
			}
		}
	}
}
