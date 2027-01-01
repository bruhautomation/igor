package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/setup"
)

// Every sign a password can have is on the keyboard.
func TestKeysForAll(t *testing.T) {
	all := strings.Join(letterKeys, "") + strings.ToUpper(strings.Join(letterKeys, "")) + strings.Join(signKeys, "") + strings.Join(moreKeys, "") + " "
	for c := ' '; c <= '~'; c++ {
		if !strings.ContainsRune(all, c) {
			t.Errorf("there is no key for %q", c)
		}
	}
}

// The network is chosen on the screen, on any shape of it.
func TestChooses(t *testing.T) {
	for _, size := range [][2]int{{1280, 800}, {800, 1280}, {1024, 600}, {800, 480}, {480, 480}, {1920, 1200}} {
		b := newBench(t, size[0], size[1])
		var got []setup.Choice
		looked, asked := 0, 0
		b.dev.Touch = make(chan hw.Touch)
		b.Do.Join = func(c setup.Choice) { got = append(got, c) }
		b.Do.Networks = func(look bool) {
			if asked++; look {
				looked++
			}
		}
		b.run(6 * time.Second)
		find := func(id string) *part {
			v := b.view(b.topLayer())
			for i := range v.parts {
				if v.parts[i].id == id {
					return &v.parts[i]
				}
			}
			return nil
		}
		press := func(id string) {
			t.Helper()
			p := find(id)
			if p == nil {
				t.Fatalf("%v: there is no %s", size, id)
			}
			b.tap((p.r.Min.X+p.r.Max.X)/2, (p.r.Min.Y+p.r.Max.Y)/2)
			b.run(700 * time.Millisecond)
		}
		write := func(text string) {
			t.Helper()
			for _, l := range text {
				if l == ' ' {
					press("kspace")
					continue
				}
				if l >= 'A' && l <= 'Z' {
					press("kshift")
				}
				rows := letterKeys
				if !strings.ContainsRune(strings.Join(rows, ""), rune(strings.ToLower(string(l))[0])) {
					press("ksigns")
					if rows = signKeys; !strings.ContainsRune(strings.Join(rows, ""), l) {
						press("kmore")
						rows = moreKeys
					}
				}
				for i, r := range rows {
					if j := strings.Index(r, strings.ToLower(string(l))); j >= 0 {
						press("k" + fmt.Sprint(i, j))
						break
					}
				}
				if len(rows) > 0 && &rows[0] == &moreKeys[0] {
					press("kmore")
				}
				if &rows[0] != &letterKeys[0] {
					press("ksigns")
				}
			}
		}
		is := setup.State{Phase: setup.Open, Network: "Echo Show 8 4F2A", Page: "http://192.168.4.1", Looks: true}
		b.Nets = []setup.Network{{Name: "Home", Signal: -48, Lock: true}, {Name: "Café guests", Signal: -60}}
		for i := range 12 {
			b.Nets = append(b.Nets, setup.Network{Name: fmt.Sprintf("Neighbor with a rather long name %d", i), Signal: -62 - 3*i, Lock: true})
		}
		b.Setting(is)
		b.run(time.Second)
		b.shoot("networks")

		press("net0")
		if asked == 0 {
			t.Errorf("%v: nobody is told that somebody is here", size)
		}
		write("short")
		press("ksave")
		if len(got) != 0 {
			t.Fatalf("%v: a password that cannot be one was taken: %v", size, got)
		}
		press("close")
		if b.setting.to != 0 || !b.joining() {
			t.Errorf("%v: it does not go back to the list", size)
		}
		press("net0")
		write(`aB3 $|  x`)
		b.shoot("password")
		press("show")
		b.shoot("password-read")
		press("ksave")
		if len(got) != 1 || got[0] != (setup.Choice{Name: "Home", Password: `aB3 $|  x`}) {
			t.Fatalf("%v: %+v", size, got)
		}
		if len(b.typing.text) != 0 {
			t.Errorf("%v: the password is kept", size)
		}
		is.Phase, is.To = setup.Joining, "Home"
		b.Setting(is)
		b.run(time.Second)
		is = setup.State{Phase: setup.Open, Network: is.Network, Page: is.Page, Looks: true, Known: true, Trouble: "The password for “Home” was not right."}
		b.Setting(is)
		b.run(time.Second)
		b.shoot("networks-again")

		seen := map[string]bool{}
		for range 14 {
			for i := 0; find(fmt.Sprint("net", i)) != nil; i++ {
				seen[strings.SplitN(find(fmt.Sprint("net", i)).key, " true ", 2)[0]] = true
			}
			if find("more") == nil {
				break
			}
			press("more")
		}
		if len(seen) < len(b.Nets) {
			t.Errorf("%v: only %d of %d networks can be reached", size, len(seen), len(b.Nets))
		}
		b.nearAt = 0
		b.run(300 * time.Millisecond)
		if find("net1") != nil { // an open one needs nothing more
			press("net1")
			if len(got) != 2 || got[1] != (setup.Choice{Name: "Café guests"}) {
				t.Errorf("%v: %+v", size, got)
			}
			b.Setting(setup.State{Phase: setup.Joining, To: "Café guests", Network: is.Network})
			b.Setting(is)
			b.run(time.Second)
		}
		n := len(got)
		press("other")
		b.shoot("other")
		write("Attic 5")
		press("ksave")
		if b.typing.net == nil || b.typing.net.name != "Attic 5" {
			t.Fatalf("%v: it does not ask for the password", size)
		}
		press("ksave") // without one
		if len(got) != n+1 || got[n] != (setup.Choice{Name: "Attic 5"}) {
			t.Errorf("%v: %+v", size, got)
		}
		b.Setting(setup.State{Phase: setup.Joining, To: "Attic 5", Network: is.Network})
		b.Setting(is)
		b.run(time.Second)
		press("look")
		if looked != 1 {
			t.Errorf("%v: it does not look again", size)
		}
		b.Setting(is)
		b.run(time.Second)
		press("net0")
		b.Setting(setup.State{Phase: setup.Looking, Network: is.Network, Known: true})
		b.run(time.Second)
		if b.setting.to != 0 {
			t.Errorf("%v: somebody writes for nothing", size)
		}
		b.Setting(is)
		b.run(time.Second)
		press("later")
		if b.joining() {
			t.Errorf("%v: it cannot be put away", size)
		}
		b.OpenSettings("about")
		b.run(time.Second)
		press("device.name")
		if b.typing == nil || b.typing.net != nil {
			t.Errorf("%v: the keyboard still asks for a password", size)
		}
	}
}

// A screen that cannot be touched only has the code.
func TestOnlyCode(t *testing.T) {
	b := newBench(t, 1280, 800)
	b.run(6 * time.Second)
	b.Do.Join = func(setup.Choice) {}
	b.Setting(setup.State{Phase: setup.Open, Network: "Show", Page: "http://192.168.4.1"})
	b.run(time.Second)
	for _, p := range b.home.parts {
		if p.id == "other" {
			t.Error("it asks for a finger")
		}
	}
}
