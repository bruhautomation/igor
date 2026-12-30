package main

import "testing"

func TestAgree(t *testing.T) {
	type step struct{ button, setting, want bool }
	for name, c := range map[string]struct {
		mutes, unmutes bool // what the program can have the hardware do
		steps          []step
	}{
		"both by program":                 {true, true, []step{{false, false, false}, {false, true, true}, {true, true, true}, {true, false, false}, {false, false, false}, {true, false, true}}},
		"only the button gives them back": {true, false, []step{{false, true, true}, {true, true, true}, {true, false, true}, {true, true, true}, {false, true, false}}},
		"only the button does anything":   {false, false, []step{{false, true, true}, {false, true, true}, {false, false, false}, {true, false, true}, {true, false, true}, {false, true, false}}},
	} {
		a := agree{}
		for i, s := range c.steps {
			got := a.next(s.button, s.setting, func(on bool) bool { return on && c.mutes || !on && c.unmutes })
			if got != s.want {
				t.Errorf("%s, step %d: %v, want %v", name, i, got, s.want)
			}
		}
	}
}
