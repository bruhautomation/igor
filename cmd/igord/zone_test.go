package main

import (
	"testing"
	"time"
)

func TestPlace(t *testing.T) {
	winter, summer := time.Date(2026, 12, 30, 16, 0, 0, 0, time.UTC), time.Date(2026, 7, 1, 16, 0, 0, 0, time.UTC)
	for name, want := range map[string][2]int{"EST5EDT,M3.2.0,M11.1.0": {11, 12}, "CET-1CEST,M3.5.0,M10.5.0/3": {17, 18}, "MST7": {9, 9}, "UTC": {16, 16}} {
		z := place(name)
		if z == nil {
			t.Error(name, "was not understood")
			continue
		}
		if a, b := winter.In(z).Hour(), summer.In(z).Hour(); a != want[0] || b != want[1] {
			t.Error(name, a, b)
		}
	}
	for _, name := range []string{"", "nonsense", "no such/zone", "x9"} {
		if z := place(name); z != nil {
			t.Error(name, z)
		}
	}
}
