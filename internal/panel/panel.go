// Package panel is OpenIgor in Home Assistant's side bar: every device's settings in one place, and the
// same setting on many devices at once. What there is to set comes from the devices themselves.
package panel

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bruhautomation/openigor/internal/lights"
	"github.com/bruhautomation/openigor/internal/settings"
	"github.com/bruhautomation/openigor/internal/voice"
	"github.com/bruhautomation/openigor/internal/web"
)

//go:embed page.html
var page []byte

// Panel is it.
type Panel struct {
	Dir  string // where it keeps what lets it in, and the saved sets
	Find func(context.Context) ([]Found, error)
	New  func(context.Context) ([]New, []Room, error)     // what could be added; nil when nothing can
	Add  func(ctx context.Context, id, room string) error // adds it
	From string                                           // the only address it answers, Home Assistant's own; "" is any

	mu    sync.Mutex
	kept  kept
	known map[string]Found
	http  *http.Client
}

type kept struct {
	Keys map[string]string         `json:"keys"` // by device
	Sets map[string]map[string]any `json:"sets"` // settings put by, under a name
}

// Setup reads what was kept.
func (p *Panel) Setup() error {
	p.known = map[string]Found{}
	// A device that is away must not hold up the others. Its page never sends one on elsewhere.
	p.http = &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	b, err := os.ReadFile(p.path())
	if err == nil {
		err = json.Unmarshal(b, &p.kept)
	} else if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	if p.kept.Keys == nil {
		p.kept.Keys = map[string]string{}
	}
	if p.kept.Sets == nil {
		p.kept.Sets = map[string]map[string]any{}
	}
	return err
}

func (p *Panel) path() string { return filepath.Join(p.Dir, "panel.json") }

// keep writes it down; p.mu is held.
func (p *Panel) keep() {
	b, _ := json.Marshal(p.kept)
	if err := settings.Write(p.path(), b); err != nil {
		slog.Error("The panel could not keep its file", "err", err)
	}
}

var errClosed = errors.New("it does not let the panel in")

// ask sends a device one question. An address that is not one of a home's network is not asked.
func (p *Panel) ask(ctx context.Context, f Found, method, path string, body any) ([]byte, error) {
	host := f.Address
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if ip := net.ParseIP(host); ip == nil || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() {
		return nil, errors.New("its address is not known")
	}
	send := func() (*http.Response, error) {
		var r io.Reader
		if body != nil {
			b, err := json.Marshal(body)
			if err != nil {
				return nil, err
			}
			r = bytes.NewReader(b)
		}
		q, err := http.NewRequestWithContext(ctx, method, "http://"+f.Address+path, r)
		if err != nil {
			return nil, err
		}
		q.Header.Set("X-Igor", "1")
		p.mu.Lock()
		if k := p.kept.Keys[f.ID]; k != "" {
			q.AddCookie(&http.Cookie{Name: "igor", Value: k})
		}
		p.mu.Unlock()
		return p.http.Do(q)
	}
	resp, err := send()
	if err == nil && resp.StatusCode == http.StatusUnauthorized {
		resp.Body.Close()
		if err = p.enter(ctx, f); err == nil {
			resp, err = send()
		}
	}
	if err != nil {
		if errors.Is(err, errClosed) {
			return nil, err
		}
		return nil, errors.New("it does not answer")
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, errors.New("it stopped answering")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("it said: %s", strings.TrimSpace(string(b[:min(len(b), 200)])))
	}
	return b, nil
}

// enter gives a device its code, and keeps what it gives back.
func (p *Panel) enter(ctx context.Context, f Found) error {
	if f.Code == "" {
		return errClosed
	}
	b, _ := json.Marshal(map[string]string{"code": f.Code})
	q, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+f.Address+"/api/enter", bytes.NewReader(b))
	if err != nil {
		return err
	}
	q.Header.Set("X-Igor", "1")
	resp, err := p.http.Do(q)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	for _, c := range resp.Cookies() {
		if resp.StatusCode == http.StatusOK && c.Name == "igor" {
			p.mu.Lock()
			p.kept.Keys[f.ID] = c.Value
			p.keep()
			p.mu.Unlock()
			return nil
		}
	}
	return errClosed
}

// one is a device as the page gets it.
type one struct {
	ID      string     `json:"id"`
	Room    string     `json:"room"`
	Address string     `json:"address"`
	Problem string     `json:"problem,omitempty"`
	Is      *web.State `json:"is,omitempty"`
	Name    string     `json:"name"`
}

func (p *Panel) devices(w http.ResponseWriter, r *http.Request) {
	all, err := p.Find(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	out := make([]one, len(all))
	known := map[string]Found{}
	var wg sync.WaitGroup
	for i, f := range all {
		known[f.ID] = f
		out[i] = one{ID: f.ID, Name: f.Name, Room: f.Room, Address: f.Address}
		wg.Go(func() {
			b, err := p.ask(r.Context(), f, http.MethodGet, "/api/state?all=1", nil)
			if err == nil {
				err = json.Unmarshal(b, &out[i].Is)
			}
			if err != nil {
				out[i].Problem, out[i].Is = err.Error(), nil
				if errors.Is(err, errClosed) && f.Code == "" {
					out[i].Problem = "its OpenIgor is too old for this panel"
				}
			}
		})
	}
	wg.Wait()
	p.mu.Lock()
	p.known = known
	sets := maps.Clone(p.kept.Sets)
	p.mu.Unlock()
	var pages []string // in their order
	for _, g := range settings.Groups {
		pages = append(pages, g.ID)
	}
	var order []string
	for _, d := range settings.List {
		order = append(order, d.Key)
	}
	answer(w, map[string]any{"devices": out, "sets": sets, "pages": pages, "order": order})
}

func answer(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (p *Panel) device(id string) (Found, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	f, ok := p.known[id]
	return f, ok
}

// result is how it went on one device.
type result struct {
	Problem string            `json:"problem,omitempty"` // with all of it
	Bad     map[string]string `json:"bad,omitempty"`     // with single settings
}

// apply gives many devices the same settings. Each gets only those it has.
func (p *Panel) apply(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Devices map[string][]string // which device, and which of the settings it has
		Set     map[string]any
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&q); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	out := map[string]*result{}
	var wg sync.WaitGroup
	for id, has := range q.Devices {
		a := &result{}
		out[id] = a
		f, ok := p.device(id)
		if !ok {
			a.Problem = "it is not in Home Assistant any more"
			continue
		}
		set := map[string]any{}
		for _, k := range has {
			if v, ok := q.Set[k]; ok {
				set[k] = v
			}
		}
		if len(set) == 0 {
			continue
		}
		wg.Go(func() {
			b, err := p.ask(r.Context(), f, http.MethodPost, "/api/set", map[string]any{"set": set})
			if err == nil {
				err = json.Unmarshal(b, &a.Bad)
			}
			if err != nil {
				a.Problem = err.Error()
			}
		})
	}
	wg.Wait()
	answer(w, out)
}

// sets puts settings by under a name, or with none of them forgets the name.
func (p *Panel) sets(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Name string
		Set  map[string]any
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&q); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	q.Name = strings.TrimSpace(q.Name)
	if q.Name == "" || len(q.Name) > 60 {
		http.Error(w, "A name of up to 60 letters is needed.", http.StatusBadRequest)
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(q.Set) == 0 {
		delete(p.kept.Sets, q.Name)
	} else if len(p.kept.Sets) < 100 {
		p.kept.Sets[q.Name] = q.Set
	}
	p.keep()
	answer(w, p.kept.Sets)
}

// ring answers with what a ring would show, picture by picture, 30 a second: made by the very code
// that drives the real ones.
func (p *Panel) ring(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Set  map[string]any
		Show string
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&q); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if q.Set == nil {
		q.Set = map[string]any{}
	}
	var s lights.State
	q.Set["voice.mute"] = q.Show == "mute"
	s.Dress(settings.Memory(q.Set), time.Date(2000, 1, 1, 12, 0, 0, 0, time.Local))
	s.Ringing = q.Show == "ring"
	s.Phase = map[string]voice.Phase{"listen": voice.Listening, "think": voice.Thinking, "reply": voice.Replying}[q.Show]
	const n = 12
	var out [][n][3]uint8
	for i := range 180 {
		t := float64(i) / 30
		f, _ := lights.Frame(s, -1, t, murmur(t), n)
		out = append(out, [n][3]uint8(f))
	}
	answer(w, out)
}

// murmur is how loud somebody talking would be.
func murmur(t float64) float64 {
	loud := []float64{.1, .7, .5, .8, .3, .6, .1, .05, .7, .9, .4, .6, .2, .1}
	i := int(t * 5)
	a, b, f := loud[i%len(loud)], loud[(i+1)%len(loud)], t*5-float64(i)
	return a + (b-a)*f
}

// Handler is the page and all it needs.
func (p *Panel) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("GET /api/devices", p.devices)
	mux.HandleFunc("GET /api/new", func(w http.ResponseWriter, r *http.Request) {
		if p.New == nil {
			answer(w, map[string]any{"new": []New{}, "rooms": []Room{}})
			return
		}
		all, rooms, err := p.New(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		answer(w, map[string]any{"new": all, "rooms": rooms})
	})
	mux.HandleFunc("POST /api/add", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ ID, Room string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1000)).Decode(&q) != nil || p.Add == nil {
			http.Error(w, "That could not be read.", http.StatusBadRequest)
			return
		}
		if err := p.Add(r.Context(), q.ID, q.Room); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
		}
	})
	mux.HandleFunc("POST /api/apply", p.apply)
	mux.HandleFunc("POST /api/sets", p.sets)
	mux.HandleFunc("POST /api/ring", p.ring)
	mux.HandleFunc("GET /api/screen/{id}", func(w http.ResponseWriter, r *http.Request) {
		if f, ok := p.device(r.PathValue("id")); ok {
			if b, err := p.ask(r.Context(), f, http.MethodGet, "/api/screen.png", nil); err == nil {
				w.Header().Set("Content-Type", "image/png")
				w.Header().Set("Cache-Control", "no-store")
				_, _ = w.Write(b)
				return
			}
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("POST /api/find/{id}", func(w http.ResponseWriter, r *http.Request) {
		f, ok := p.device(r.PathValue("id"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		if _, err := p.ask(r.Context(), f, http.MethodPost, "/api/find", nil); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
		}
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if host, _, _ := net.SplitHostPort(r.RemoteAddr); p.From != "" && !slices.Contains([]string{p.From, "127.0.0.1", "::1"}, host) {
			http.Error(w, "Open it from Home Assistant.", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; connect-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; base-uri 'none'; form-action 'none'")
		if r.Method == http.MethodPost && r.Header.Get("X-Igor") == "" {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}
