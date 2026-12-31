package ui

import (
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/setup"
)

// The first page says how to bring the device into a network, for as long as that is needed.
func TestJoins(t *testing.T) {
	for _, size := range [][2]int{{1280, 800}, {800, 480}, {720, 1280}} {
		b := newBench(t, size[0], size[1], false)
		b.run(5 * time.Second)
		is := setup.State{Phase: setup.Open, Network: "Echo Show 8 4F2A", Page: "http://192.168.4.1"}
		b.Setting(is)
		b.run(time.Second)
		if !b.joining() {
			t.Fatal("it is not shown")
		}
		b.shoot("join")
		_ = b.Set.Set("saver.after", 1.)
		b.run(3 * time.Minute)
		if b.saved.to != 0 {
			t.Error("the screensaver hides it")
		}
		is.Trouble, is.Known = "The password for “Home” was not right.", true
		b.Setting(is)
		b.run(time.Second)
		b.shoot("join-again")
		is.Phase, is.To = setup.Joining, "Home"
		b.Setting(is)
		b.run(time.Second)
		b.shoot("joining")
		is.Phase = setup.Open
		b.Setting(is)
		b.run(time.Second)
		for _, p := range b.home.parts {
			if p.id == "later" {
				b.tap((p.r.Min.X+p.r.Max.X)/2, (p.r.Min.Y+p.r.Max.Y)/2)
			}
		}
		b.run(time.Second)
		if b.joining() {
			t.Error("it cannot be put away")
		}
		b.Setting(setup.State{Reset: 7})
		b.run(500 * time.Millisecond)
		b.shoot("reset")
		b.Setting(setup.State{})
		b.run(5 * time.Second)
	}
}

func TestInvite(t *testing.T) {
	if s := invite(`Kai's; "Dot"`); s != `WIFI:T:nopass;S:Kai's\; \"Dot\";;` {
		t.Error(s)
	}
}
