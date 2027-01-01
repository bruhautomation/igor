package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/bruhautomation/openigor/internal/ha"
	"github.com/bruhautomation/openigor/internal/hw/linux"
	"github.com/bruhautomation/openigor/internal/profile"
	"github.com/bruhautomation/openigor/internal/settings"
	"github.com/bruhautomation/openigor/internal/setup"
	"github.com/bruhautomation/openigor/internal/ui"
)

// rootAsk is the file in the folder for root that asks for what only root may do: see setup.Watch.
const rootAsk = "reset"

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
			g.post(func(s *ui.Shell) {
				if s.Setting(is); is.Waits {
					s.Say("restart", "Finishing the update first")
				}
			})
			if is.Phase == setup.Open && g.shell != nil {
				go g.networks()
			}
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

// ask asks root's page for something: the same one that phones get.
func (g *igor) ask(method, path string, body any) ([]byte, error) {
	is := g.joins.Load()
	if is == nil || is.Page == "" {
		return nil, errors.New("It is not looking for a network.")
	}
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	r, err := http.NewRequestWithContext(g.ctx, method, is.Page+path, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	r.Header.Set("X-Igor", "1")
	c := http.Client{Transport: toPage, Timeout: 5 * time.Second}
	a, err := c.Do(r)
	if err != nil {
		slog.Warn("The setup page does not answer", "err", err)
		return nil, errors.New("That did not work. Try again.")
	}
	defer a.Body.Close()
	b, err = io.ReadAll(io.LimitReader(a.Body, 1<<20))
	if err == nil && a.StatusCode != http.StatusOK {
		err = errors.New(strings.TrimSpace(string(b)))
	}
	return b, err
}

// networks has the screen know which there are.
func (g *igor) networks() {
	var a struct{ Near []setup.Network }
	b, err := g.ask(http.MethodGet, "/setup/state", nil)
	if err == nil {
		err = json.Unmarshal(b, &a)
	}
	if err != nil {
		slog.Warn("The networks are not known", "err", err)
		return
	}
	g.post(func(s *ui.Shell) { s.Nets = a.Near })
}

// tell passes on what somebody wants at the screen, which shows it as done already.
func (g *igor) tell(path string, body any) {
	if _, err := g.ask(http.MethodPost, path, body); err != nil {
		g.post(func(s *ui.Shell) {
			if is := g.joins.Load(); is != nil {
				s.Setting(*is)
			}
			s.Say("info", err.Error())
		})
	}
}

// pageAt is where root's page answers.
var pageAt = filepath.Join(setup.Dir, "page")

// toPage leads to root's page, wherever it is asked to go.
var toPage = &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
	return (&net.Dialer{}).DialContext(ctx, "unix", pageAt)
}}

// door is the page of the setup while the device's own network is open: whoever is in that one gets it for everything.
func (g *igor) door() func(http.ResponseWriter, *http.Request) bool {
	to, _ := url.Parse("http://setup")
	p := &httputil.ReverseProxy{
		Rewrite:   func(r *httputil.ProxyRequest) { r.SetURL(to); r.Out.Host = r.In.Host },
		Transport: toPage,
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

// root has root do something; nil where there is nobody to do it. A system from before 0.9.7 only knows how to erase.
func (g *igor) root(in, what string) func() error {
	if in == "" {
		return nil
	}
	is, ok := setup.Read(setup.Dir)
	for i := 0; !ok && i < 20 && !g.rootless; i++ { // both start at the same time
		time.Sleep(100 * time.Millisecond)
		is, ok = setup.Read(setup.Dir)
	}
	g.rootless = !ok
	if !ok || what != setup.AskErase && !is.Power || what == setup.AskOff && g.dev.Power == nil {
		return nil
	}
	return func() error {
		_ = g.set.Save()
		return os.WriteFile(filepath.Join(in, rootAsk), []byte(what+"\n"), 0o600)
	}
}
