package main

import (
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/bt"
)

func TestPausedPhoneLeaves(t *testing.T) {
	var r radio
	if r.gone(nil) {
		t.Error("nothing was paused")
	}
	r.song.held = time.Now()
	if r.gone([]bt.Phone{{}, {Here: true}}) || r.song.held.IsZero() {
		t.Error("it is still there")
	}
	if !r.gone([]bt.Phone{{}}) || !r.song.held.IsZero() {
		t.Error("it left, and its song stayed")
	}
	r.song.plays, r.song.held = true, time.Now()
	if r.gone(nil) {
		t.Error("it plays")
	}
}
