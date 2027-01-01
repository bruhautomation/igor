package main

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/bruhautomation/igor/internal/hw/linux"
	"github.com/bruhautomation/igor/internal/profile"
	"github.com/bruhautomation/igor/internal/setup"
)

// watchOver is what root runs beside the program: it brings the device into a network, and erases everything when
// somebody holds the buttons for it. That works while the program does not.
func watchOver(device, state, in string) error {
	f, err := profile.Read(device)
	if err != nil {
		return err
	}
	w := &setup.Wlan{Dir: setup.Dir, Card: "wlan0", Air: os.Getenv("AIR"), AirOn: os.Getenv("AIR_ON"), File: "/data/wifi/wpa.conf", IP: netip.MustParseAddr("192.168.4.1"), Low: f.Wifi.Prefer == "2.4GHz", Bound: setup.Data}
	s := &setup.Setup{Dir: setup.Dir, Page: "http://192.168.4.1", Radio: w, Times: setup.Usual, Name: func() string { return called(state, f.ShortName()) }}
	if err := s.Begin(); err != nil {
		return err
	}
	ctx := context.Background()
	if err := s.Doors(ctx, 1000); err != nil {
		return err
	}
	go func() { w.Steady(); s.Run(ctx) }()
	go s.Mind(ctx)
	has := f.Buttons.Names
	keys := linux.OpenKeys(has, f.Buttons.Keys)
	names := []string{}
	for _, n := range f.Buttons.Keys {
		names = append(names, n)
	}
	s.Watch(ctx, keys, setup.HoldOf(names), filepath.Join(in, rootAsk), func(what string) {
		if what == setup.AskErase {
			s.Erase("/data", setup.Restart)
			return
		}
		s.Settle(func() bool {
			if b, err := os.ReadFile("/data/igor-app/try"); err == nil && len(b) > 0 {
				return true
			}
			i := filepath.Join(device, "install")
			if _, err := os.Stat(i); err != nil {
				return false
			}
			return exec.Command("sh", i, "trial").Run() == nil
		}, 100*time.Second)
		setup.Leave(what == setup.AskOff, func() {
			if err := exec.Command("sh", filepath.Join(filepath.Dir(device), "keep"), "now", state).Run(); err != nil {
				slog.Warn("The settings could not be saved", "err", err)
			}
		})
	})
	return errors.New("it was erased, or is on its way out")
}

// lend is the other thing root runs: it lends the kernel's Bluetooth radio to the program.
func lend() error { return linux.Radio(linux.RadioDoor, 1000) }
