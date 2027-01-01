package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bruhautomation/igor/internal/setup"
	"github.com/bruhautomation/igor/internal/web"
)

// ether is a radio with one network, which wants one password.
type ether struct {
	mu    sync.Mutex
	open  bool
	scans int
	tried *setup.Choice
	kept  string
}

func (e *ether) with(f func()) { e.mu.Lock(); defer e.mu.Unlock(); f() }
func (e *ether) Scan() []setup.Network {
	e.with(func() { e.scans++ })
	return []setup.Network{{Name: "Home", Signal: -40, Lock: true}}
}
func (e *ether) Open(string) error { e.with(func() { e.open = true }); return nil }
func (e *ether) Close()            { e.with(func() { e.open = false }) }
func (e *ether) Address() (at string) {
	e.with(func() {
		if !e.open && e.tried != nil && e.tried.Password == "the right one" {
			at = "192.0.2.4"
		}
	})
	return at
}
func (e *ether) Phones() int        { return 0 }
func (e *ether) Known() bool        { return false }
func (e *ether) Try(c setup.Choice) { e.with(func() { e.tried = &c }) }
func (e *ether) Keep() error        { e.with(func() { e.kept = e.tried.Name }); return nil }
func (e *ether) Drop()              { e.with(func() { e.tried = nil }) }
func (e *ether) Why() string        { return "The password was not right." }
func (e *ether) Refused() bool      { return true }
func (e *ether) Link() setup.Link   { return setup.Link{Name: e.kept, Address: e.Address()} }
func (e *ether) Again()             {}
func (e *ether) Nearer() string     { return "" }
func (e *ether) Move(string) bool   { return false }
func (e *ether) Answers() bool      { return true }

// What is chosen on the screen gets to root, and what root says gets to the screen.
func TestChosenHere(t *testing.T) {
	dir, air := t.TempDir(), &ether{}
	s := &setup.Setup{Dir: dir, Page: "http://192.168.4.1", Radio: air, Name: func() string { return "Panel" },
		Times: setup.Times{First: 50 * time.Millisecond, Join: 50 * time.Millisecond, Again: time.Hour, Look: 50 * time.Millisecond, Step: time.Millisecond}}
	if err := s.Begin(); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	if err := s.Doors(ctx, os.Getuid()); err != nil {
		t.Fatal(err)
	}
	was := pageAt
	pageAt = filepath.Join(dir, "page")
	defer func() { pageAt = was }()
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	g := &igor{ctx: ctx}
	until := func(what string, ok func(setup.State) bool) {
		t.Helper()
		for range 2000 {
			if is, _ := setup.Read(dir); ok(is) {
				g.joins.Store(&is)
				return
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatal("never: " + what)
	}
	if _, err := g.ask("GET", "/setup/state", nil); err == nil {
		t.Error("it asks before there is anything to ask")
	}
	until("open", func(is setup.State) bool { return is.Phase == setup.Open })
	if b, err := g.ask("GET", "/setup/state", nil); err != nil || !strings.Contains(string(b), `"Home"`) {
		t.Errorf("%s %v", b, err)
	}
	if _, err := g.ask("POST", "/setup/join", setup.Choice{Name: "Home", Password: "short"}); err == nil || err.Error() != "A Wi-Fi password has 8 to 63 characters." {
		t.Error("the screen is not told why:", err)
	}
	if _, err := g.ask("POST", "/setup/look", nil); err != nil {
		t.Error(err)
	}
	until("another look", func(is setup.State) bool {
		n := 0
		air.with(func() { n = air.scans })
		return n == 2 && is.Phase == setup.Open
	})
	if _, err := g.ask("POST", "/setup/join", setup.Choice{Name: "Home", Password: "a wrong one"}); err != nil {
		t.Error(err)
	}
	until("the reason", func(is setup.State) bool { return is.Phase == setup.Open && is.Trouble != "" })
	if _, err := g.ask("POST", "/setup/join", setup.Choice{Name: "Home", Password: "the right one"}); err != nil {
		t.Error(err)
	}
	<-done
	if air.kept != "Home" {
		t.Error("it is not in the network")
	}

	// In it, the settings ask at the other door.
	ownWas := ownAt
	ownAt = filepath.Join(dir, "own")
	defer func() { ownAt = ownWas }()
	g.web = &web.Server{Wifi: toOwn()}
	if b, err := g.own("GET", "/api/wifi", nil); err != nil || !strings.Contains(string(b), `"name":"Home"`) {
		t.Errorf("%s %v", b, err)
	}
	if _, err := g.own("POST", "/api/wifi/join", []byte(`{"Name":"Home","Password":"short"}`)); err == nil || err.Error() != "A Wi-Fi password has 8 to 63 characters." {
		t.Error("the screen is not told why:", err)
	}
}
