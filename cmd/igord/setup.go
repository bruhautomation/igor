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
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/bruhautomation/igor/internal/ha"
	"github.com/bruhautomation/igor/internal/settings"
	"github.com/bruhautomation/igor/internal/setup"
	"github.com/bruhautomation/igor/internal/ui"
)

// rootAsk is the file in the folder for root that asks for what only root may do: see setup.Watch.
const rootAsk = "reset"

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

// ownAt is where root answers what only this program asks it: see setup.Own.
var ownAt = filepath.Join(setup.Dir, "own")

// nets hands on what is asked about the Wi-Fi; nil where that is not root's to change.
func (g *igor) nets() http.Handler {
	if is, ok := g.rooted(); !ok || !is.Wifi {
		return nil
	}
	return toOwn()
}

func toOwn() http.Handler {
	return &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) { r.Out.URL.Scheme, r.Out.URL.Host = "http", "own" },
		Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", ownAt)
		}},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			slog.Warn("Nobody answers for the Wi-Fi", "err", err)
			http.Error(w, "That did not work. Try again.", http.StatusBadGateway)
		},
	}
}

// net is that for the screen.
func (g *igor) net(what string, c setup.Choice) {
	said := ""
	if what != "" {
		b, _ := json.Marshal(c)
		if _, err := g.own(http.MethodPost, "/api/wifi/"+what, b); err != nil {
			said = err.Error()
		}
	}
	var is setup.Wifi
	b, err := g.own(http.MethodGet, "/api/wifi", nil)
	if err == nil {
		err = json.Unmarshal(b, &is)
	}
	g.post(func(s *ui.Shell) {
		if err == nil {
			s.Wifi = &is
		}
		if said != "" {
			s.Say("info", said)
		}
	})
}

// own asks for it in the program itself.
func (g *igor) own(method, path string, body []byte) ([]byte, error) {
	r, err := http.NewRequestWithContext(g.ctx, method, path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	w := &answer{code: http.StatusOK, head: http.Header{}}
	if g.web.Wifi.ServeHTTP(w, r); w.code != http.StatusOK {
		return nil, errors.New(strings.TrimSpace(w.String()))
	}
	return w.Bytes(), nil
}

// answer is what comes back.
type answer struct {
	bytes.Buffer
	code int
	head http.Header
}

func (a *answer) Header() http.Header { return a.head }
func (a *answer) WriteHeader(c int)   { a.code = c }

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
		if r.Method == http.MethodPost && r.URL.Path == "/setup/join" {
			g.homeward(r)
		}
		p.ServeHTTP(w, r)
		return true
	}
}

// homeward keeps the address of Home Assistant, when somebody gave one along with the network.
func (g *igor) homeward(r *http.Request) {
	b, err := io.ReadAll(io.LimitReader(r.Body, 4096))
	r.Body, r.ContentLength = io.NopCloser(bytes.NewReader(b)), int64(len(b))
	var q struct{ Home string }
	if err != nil || json.Unmarshal(b, &q) != nil || q.Home == "" || len(q.Home) > 200 {
		return
	}
	if h, err := hostOf(q.Home); err == nil {
		_ = g.set.Set(homeKey, h)
	}
}

// rooted is what root can do, and whether it is there.
func (g *igor) rooted() (setup.State, bool) {
	is, ok := setup.Read(setup.Dir)
	for i := 0; !ok && i < 20 && !g.rootless; i++ { // both start at the same time
		time.Sleep(100 * time.Millisecond)
		is, ok = setup.Read(setup.Dir)
	}
	g.rootless = !ok
	return is, ok
}

// root has root do something; nil where there is nobody to do it. A system from before 0.9.7 only knows how to erase.
func (g *igor) root(in, what string) func() error {
	if in == "" {
		return nil
	}
	is, ok := g.rooted()
	if !ok || what != setup.AskErase && !is.Power || what == setup.AskOff && g.dev.Power == nil {
		return nil
	}
	return func() error {
		_ = g.set.Save()
		return os.WriteFile(filepath.Join(in, rootAsk), []byte(what+"\n"), 0o600)
	}
}
