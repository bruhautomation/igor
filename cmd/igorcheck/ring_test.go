package main

import (
	"testing"

	"github.com/bruhautomation/openigor/internal/profile"
)

func TestRing(t *testing.T) {
	l := profile.Lights{Count: 12, Front: 5, First: map[string]string{"b": "1", "a": "0"}}
	if s := ring(l); s != "" {
		t.Errorf("lights of another kind: %q", s)
	}
	l.Driver, l.Path = "strip", "/sys/x/frame"
	if s := ring(l); s != "/sys/x/frame 12 5 false rgb a=0 b=1" {
		t.Errorf("%q", s)
	}
}
