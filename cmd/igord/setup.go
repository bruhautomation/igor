package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/bruhautomation/openigor/internal/ha"
	"github.com/bruhautomation/openigor/internal/hw/linux"
	"github.com/bruhautomation/openigor/internal/profile"
	"github.com/bruhautomation/openigor/internal/settings"
	"github.com/bruhautomation/openigor/internal/setup"
	"github.com/bruhautomation/openigor/internal/ui"
)

// eraseAsk is the file in the folder for root that asks to have everything erased.
const eraseAsk = "reset"

// watchOver is what root runs beside the program: it brings the device into a network, and erases everything when
// somebody holds the buttons for it. That works while the program does not.
func watchOver(device, state, in string) error {
	f, err := profile.Read(device)
	if err != nil {
		return err
	}
	w := &setup.Wlan{Dir: setup.Dir, Card: "wlan0", Air: os.Getenv("AIR"), AirOn: os.Getenv("AIR_ON"), File: "/data/wifi/wpa.conf", IP: netip.MustParseAddr("192.168.4.1"), Bound: setup.Data}
	s := &setup.Setup{Dir: setup.Dir, Page: "http://192.168.4.1", Radio: w, Times: setup.Usual, Name: func() string { return called(state, f.ShortName()) }}
	if err := s.Begin(); err != nil {
		return err
	}
	ctx := context.Background()
	if err := s.Doors(ctx, 1000); err != nil {
		return err
	}
	go s.Run(ctx)
	has := f.Buttons.Names
	keys := linux.OpenKeys(has, f.Buttons.Keys)
	names := []string{}
	for _, n := range f.Buttons.Keys {
		names = append(names, n)
	}
	s.Watch(ctx, keys, setup.HoldOf(names), filepath.Join(in, eraseAsk), func() { s.Erase("/data", setup.Restart) })
	return errors.New("it was erased")
}

// called is the name of the device: what somebody called it, or what it calls itself.
func called(state, short string) string {
	if set, err := settings.Open(state, func(string) bool { return true }); err == nil {
		d, _ := set.Default("device.name").(string)
		if n := set.Str("device.name"); n != "" && n != d {
			return n
		}
	}
	return ha.FirstName(short, address())
}

// setups follows what root does, for as long as the program runs.
func (g *igor) setups() {
	was := setup.State{}
	t := time.NewTicker(300 * time.Millisecond)
	defer t.Stop()
	for {
		is, _ := setup.Read(setup.Dir)
		if is != was {
			was = is
			g.joins.Store(&is)
			g.post(func(s *ui.Shell) { s.Setting(is) })
			if g.lights != nil {
				g.lights.Joins(is.Phase == setup.Open, is.Phase == setup.Joining || is.Phase == setup.Looking, float64(is.Reset), is.Erasing)
			}
		}
		select {
		case <-g.ctx.Done():
			return
		case <-t.C:
		}
	}
}

// joins is what root does now.
type joins = atomic.Pointer[setup.State]

// door is the page of the setup while the device's own network is open: whoever is in that one gets it for everything.
func (g *igor) door() func(http.ResponseWriter, *http.Request) bool {
	to, _ := url.Parse("http://setup")
	p := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) { r.SetURL(to); r.Out.Host = r.In.Host },
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", filepath.Join(setup.Dir, "page"))
		}},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			slog.Warn("The setup page does not answer", "err", err)
			http.Error(w, "Try again in a moment.", http.StatusBadGateway)
		},
	}
	return func(w http.ResponseWriter, r *http.Request) bool {
		is := g.joins.Load()
		if is == nil || is.Phase != setup.Open && is.Phase != setup.Joining {
			return false
		}
		if a, err := netip.ParseAddrPort(r.RemoteAddr); err == nil && a.Addr().Unmap().IsLoopback() {
			return false // base/update looks whether the program does its work
		}
		p.ServeHTTP(w, r)
		return true
	}
}

// erase has root take everything away; nil where there is nobody to do it.
func (g *igor) eraser(in string) func() error {
	if _, ok := setup.Read(setup.Dir); !ok || in == "" {
		return nil
	}
	return func() error { return os.WriteFile(filepath.Join(in, eraseAsk), []byte("erase\n"), 0o600) }
}
