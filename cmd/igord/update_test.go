package main

import (
	"testing"

	esphome "github.com/ygelfand/go-esphome-device"
	"github.com/ygelfand/go-esphome-device/api"
)

// Home Assistant shows one update for a device: Igor, or Igor OS where only that is newer.
func TestShown(t *testing.T) {
	was := Version
	Version = "0.9.20"
	defer func() { Version = was }()
	for _, c := range []struct {
		in, os, latest, newOS string
		brings                bool
		title, from, to       string
	}{
		{"in", "1.0.920", "0.9.20", "1", false, "Igor", "0.9.20", "0.9.20"},
		{"in", "0.9.3", "0.9.21", "1", true, "Igor", "0.9.20", "0.9.21"}, // Igor OS comes along
		{"in", "0.9.3", "0.9.20", "1", true, "Igor OS", "0.9.3", "1"},
		{"in", "0.9.3", "0.9.20", "1", false, "Igor", "0.9.20", "0.9.20"}, // Igor Hub has none for it
		{"in", "", "0.9.20", "", false, "Igor", "0.9.20", "0.9.20"},
		{"", "0.9.3", "0.9.21", "1", true, "Igor", "0.9.20", "0.9.20"}, // nothing gets in
	} {
		g := &igor{}
		g.renew.in, g.renew.os = c.in, c.os
		u := g.updateEntity(&esphome.Update{})
		g.renew.told(c.latest, "news", c.newOS, c.brings)
		s := u.Get()
		if s.Title != c.title || s.CurrentVersion != c.from || s.LatestVersion != c.to || s.InProgress {
			t.Errorf("%+v shows %+v", c, s)
		}
		u.OnCommand(api.UpdateCommand_UPDATE_COMMAND_UPDATE)
		if s := u.Get(); s.InProgress != (c.from != c.to) || s.Title != c.title {
			t.Errorf("%+v, pressed, shows %+v", c, s)
		}
	}
}
