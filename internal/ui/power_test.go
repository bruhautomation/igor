package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/hw"
)

// The battery shows in the corner the way somebody chose, and stays clear of what else is there.
func TestBattery(t *testing.T) {
	for _, size := range [][2]int{{1280, 800}, {800, 1280}, {960, 480}} {
		for _, style := range []string{"clock", "all", "week"} {
			b := newBench(t, size[0], size[1])
			_ = b.Set.Set("home.style", style)
			b.run(5 * time.Second)
			b.Weather = sampleWeather(b.at)
			b.NoNetwork = true
			_ = b.Set.Set("voice.mute", true)
			for _, how := range []string{"both", "percent", "icon", "low"} {
				_ = b.Set.Set("battery.show", how)
				for _, p := range []int{100, 76, 12, 0} {
					b.Battery = &hw.Battery{Volts: 3.9, Percent: p, Plugged: p > 50, Charging: p == 76}
					b.run(300 * time.Millisecond)
					b.fits(how)
					cell, say, wide := b.charge()
					if shows := how != "low" || p < 20; shows != (cell || say != "") || shows != (wide > 0) || (how == "icon") != (cell && say == "") && shows {
						t.Errorf("%s at %d%%: %v %q %v", how, p, cell, say, wide)
					}
					if p != 100 {
						b.shoot("battery-" + style + "-" + how + map[int]string{76: "-charging", 12: "-low", 0: "-none"}[p])
					}
				}
			}
			// With nothing else in the corner, the battery leaves room for the weather.
			b.NoNetwork = false
			_, _ = b.Set.Set("voice.mute", false), b.Set.Set("battery.show", "both")
			b.Battery = &hw.Battery{Volts: 4.05, Percent: 100, Plugged: true, Charging: true}
			b.run(300 * time.Millisecond)
			b.fits("full")
			b.shoot("battery-" + style)
			if !slices.ContainsFunc(b.home.parts, func(p part) bool { return p.id == "weather" }) {
				t.Errorf("%v %s: the battery takes the weather's place", size, style)
			}
			b.Battery = nil
			if cell, say, wide := b.charge(); cell || say != "" || wide != 0 {
				t.Error("a battery that is not there")
			}
		}
	}
}

// Restart and power off are asked twice, and neither answers for the other or for what is on another page.
func TestPower(t *testing.T) {
	for _, size := range [][2]int{{1280, 800}, {800, 1280}, {960, 480}} {
		b := newBench(t, size[0], size[1])
		did := ""
		b.Do.Again, b.Do.Off = func() { did += "again " }, func() { did += "off " }
		b.Do.Forget, b.Paired = func() { did += "forget " }, true
		b.Battery = &hw.Battery{Volts: 3.9, Percent: 76, Plugged: true, Charging: true}
		b.run(5 * time.Second)
		b.Act("power-menu")
		b.run(time.Second)
		b.shoot("power")
		b.setTap("restart")
		b.run(300 * time.Millisecond)
		b.setTap("poweroff")
		b.run(300 * time.Millisecond)
		b.shoot("power-sure")
		if did != "" {
			t.Fatal("one touch was enough:", did)
		}
		b.setTap("poweroff")
		b.run(300 * time.Millisecond)
		b.setTap("restart")
		b.run(300 * time.Millisecond)
		if did != "off again " {
			t.Error("it did", did)
		}
		b.setTap("restart")
		b.run(7 * time.Second)
		b.setTap("restart")
		b.run(300 * time.Millisecond)
		b.open("about")
		if did != "off again " || b.now.Before(b.sure) {
			t.Error("a touch from long ago or another page counted:", did)
		}
		b.Do.Off = nil
		b.open("battery")
		b.run(time.Second)
		for _, p := range b.sets.parts {
			if p.id == "poweroff" {
				t.Error("power off where that cannot be done")
			}
		}
	}
}

func (b *bench) setTap(id string) {
	b.t.Helper()
	for _, p := range b.sets.parts {
		if p.id == id {
			b.tap((p.r.Min.X+p.r.Max.X)/2, (p.r.Min.Y+p.r.Max.Y)/2)
			b.run(300 * time.Millisecond)
			return
		}
	}
	b.t.Fatal("there is no", id)
}
