package setup

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Once the device is in a network, somebody can look at that, have it join another one or start the Wi-Fi again, from
// the settings. And it is looked after: a radio stays where it once joined, however weak that has become.

// Link is the network the device is in, and how well.
type Link struct {
	Name    string `json:"name,omitempty"`
	Signal  int    `json:"signal,omitempty"` // in dBm
	MHz     int    `json:"mhz,omitempty"`
	Address string `json:"address,omitempty"`

	at string // the access point
}

// Wifi is what the settings show.
type Wifi struct {
	Link
	Near    []Network `json:"near"`
	Phase   string    `json:"phase,omitempty"` // Looking, Joining or Again
	To      string    `json:"to,omitempty"`    // the one it joins
	Trouble string    `json:"trouble,omitempty"`
}

// Again is while the Wi-Fi starts over.
const Again = "again"

// begins says that something is done with the radio from now on. Only one thing is at a time.
func (s *Setup) begins(phase, to string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.taken || s.wifi.Phase != Off || !s.radio.TryLock() {
		return false
	}
	s.wifi.Phase, s.wifi.To, s.wifi.Trouble = phase, to, ""
	return true
}

func (s *Setup) ends(trouble string) {
	s.mu.Lock()
	s.wifi.Phase, s.wifi.To, s.wifi.Trouble = Off, "", trouble
	s.mu.Unlock()
	s.radio.Unlock()
}

// takes has the radio for a network of its own, once nobody else needs it. It answers whether that is still wanted.
func (s *Setup) takes(ctx context.Context) bool {
	s.radio.Lock()
	defer s.radio.Unlock()
	if ctx.Err() != nil || s.Radio.Address() != "" {
		return false
	}
	s.mu.Lock()
	s.taken = true
	s.mu.Unlock()
	return true
}

// Change has the device leave its network for another. If that does not work, it goes back.
func (s *Setup) Change(ctx context.Context, c Choice) bool {
	if !s.begins(Joining, c.Name) {
		return false
	}
	go func() {
		trouble := ""
		defer func() { s.ends(trouble) }()
		pause(ctx, s.Times.Step) // whoever asked shall get the answer
		s.Radio.Try(c)
		s.Radio.Again()
		if s.arrives(ctx, s.Times.Join) {
			if err := s.Radio.Keep(); err != nil {
				slog.Error("The network could not be saved", "err", err)
				trouble = "It is in “" + c.Name + "” now, but that could not be saved."
			}
			s.Radio.Drop()
			return
		}
		if trouble = s.Radio.Why(); trouble == "" {
			trouble = "“" + c.Name + "” could not be joined."
		}
		s.Radio.Drop()
		s.Radio.Again()
		s.arrives(ctx, s.Times.Look)
	}()
	return true
}

// Rejoin starts the Wi-Fi over, in the same network.
func (s *Setup) Rejoin(ctx context.Context) bool {
	if !s.begins(Again, "") {
		return false
	}
	go func() {
		pause(ctx, s.Times.Step)
		s.Radio.Again()
		trouble := ""
		if !s.arrives(ctx, s.Times.Look) {
			trouble = "No network lets it in yet. It keeps trying."
		}
		s.ends(trouble)
	}()
	return true
}

// Survey sees which networks there are, without leaving the one it is in.
func (s *Setup) Survey() bool {
	if !s.begins(Looking, "") {
		return false
	}
	go func() {
		near := s.Radio.Scan()
		s.mu.Lock()
		if len(near) > 0 {
			s.near = near
		}
		s.mu.Unlock()
		s.ends("")
	}()
	return true
}

// Own is what the program on the device itself asks for. No phone in the device's own network gets to it.
func (s *Setup) Own(ctx context.Context) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/wifi", func(w http.ResponseWriter, _ *http.Request) {
		l := s.Radio.Link()
		s.mu.Lock()
		is := s.wifi
		is.Link, is.Near = l, s.near
		s.mu.Unlock()
		if is.Near == nil {
			is.Near = []Network{}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(is)
	})
	busy := func(w http.ResponseWriter, begun bool) {
		if !begun {
			http.Error(w, "The Wi-Fi is busy. Try again in a moment.", http.StatusConflict)
		}
	}
	mux.HandleFunc("POST /api/wifi/look", func(w http.ResponseWriter, _ *http.Request) { busy(w, s.Survey()) })
	mux.HandleFunc("POST /api/wifi/again", func(w http.ResponseWriter, _ *http.Request) { busy(w, s.Rejoin(ctx)) })
	mux.HandleFunc("POST /api/wifi/join", func(w http.ResponseWriter, r *http.Request) {
		if c, ok := s.choice(w, r); ok {
			busy(w, s.Change(ctx, c))
		}
	})
	return mux
}

// choice reads what somebody chose, and says what is wrong with it.
func (s *Setup) choice(w http.ResponseWriter, r *http.Request) (c Choice, ok bool) {
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&c) != nil {
		http.Error(w, "no", http.StatusBadRequest)
		return c, false
	}
	_, near := s.Now()
	c.SAE = false
	for _, n := range near {
		c.SAE = c.SAE || n.Name == c.Name && n.SAE
	}
	if err := c.Good(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return c, false
	}
	return c, true
}

// What counts as weak, and by how much another access point has to be better to be worth it: on the way there is a
// moment without Wi-Fi, and two that are alike would be changed all the time.
const (
	weak   = -60
	margin = 10
)

// minding is what is known of the network over time.
type minding struct {
	at     string    // the access point
	next   time.Time // when to look for a better one
	wait   time.Duration
	moved  bool
	asked  time.Time // the router
	silent int
	anew   time.Time // not before then does it start over once more
}

// Mind looks after the network, for as long as the device runs: it goes where the same network is stronger, and starts
// over when the router is not reached any more though everything seems fine.
func (s *Setup) Mind(ctx context.Context) {
	var m minding
	for pause(ctx, 10*s.Times.Step) {
		s.mu.Lock()
		free := !s.taken && s.radio.TryLock()
		s.mu.Unlock()
		if free {
			m.look(s.Radio, time.Now(), s.Times.Step)
			s.radio.Unlock()
		}
	}
}

func (m *minding) look(r Radio, now time.Time, step time.Duration) {
	l := r.Link()
	if l.at == "" {
		m.at, m.silent = "", 0
		return
	}
	if l.at != m.at {
		m.at, m.wait, m.silent = l.at, 30*step, 0
		if m.moved {
			m.wait = 600 * step
		}
		m.moved, m.next = false, now.Add(m.wait)
	}
	// Looking takes the radio away for a few seconds, so it does that less and less often.
	if l.Signal < weak && !now.Before(m.next) {
		m.wait = min(2*m.wait, 3600*step)
		m.next = now.Add(m.wait)
		if to := r.Nearer(); to != "" {
			m.moved = r.Move(to)
			slog.Info("The network is stronger elsewhere", "was", l.Signal, "moved", m.moved)
			return
		}
	}
	if l.Address == "" || now.Sub(m.asked) < 60*step {
		return
	}
	if m.asked = now; r.Answers() {
		m.silent = 0
		return
	}
	if m.silent++; m.silent >= 3 && !now.Before(m.anew) {
		slog.Warn("The router does not answer, joining again")
		m.silent, m.anew = 0, now.Add(900*step)
		r.Again()
	}
}

// spot is one access point.
type spot struct {
	at, name    string
	mhz, signal int
}

// spots reads every access point from what "iw dev <x> scan" prints.
func spots(out string) (all []spot) {
	for _, l := range strings.Split(out, "\n") {
		if b, ok := strings.CutPrefix(l, "BSS "); ok {
			b, _, _ = strings.Cut(b, "(")
			all = append(all, spot{at: strings.ToLower(strings.TrimSpace(b)), signal: -100})
			continue
		}
		k, v, _ := strings.Cut(strings.TrimSpace(l), ":")
		if v = strings.TrimSpace(v); len(all) == 0 {
			continue
		}
		switch o := &all[len(all)-1]; k {
		case "freq":
			o.mhz = whole(v)
		case "signal":
			o.signal = whole(v)
		case "SSID":
			o.name = plain(v)
		}
	}
	return all
}

// whole is the number a text begins with.
func whole(v string) int {
	v, _, _ = strings.Cut(v, " ")
	f, _ := strconv.ParseFloat(v, 64)
	return int(f)
}

// better is the access point of the same network to go to, or "". low leaves the 5 GHz band out.
func better(all []spot, now Link, low bool) string {
	best, most := "", now.Signal+margin
	for _, o := range all {
		if o.at == now.at { // measured just now, like the others
			most = o.signal + margin
		}
	}
	for _, o := range all {
		if o.name == "" || o.name != now.Name || o.at == now.at || low && o.mhz > 4000 {
			continue
		}
		if o.signal >= most {
			best, most = o.at, o.signal+1
		}
	}
	return best
}

// linked reads what "iw dev <x> link" prints.
func linked(out string) (l Link) {
	for _, t := range strings.Split(out, "\n") {
		if b, ok := strings.CutPrefix(t, "Connected to "); ok {
			b, _, _ = strings.Cut(b, " ")
			l.at = strings.ToLower(b)
			continue
		}
		k, v, _ := strings.Cut(strings.TrimSpace(t), ":")
		switch v = strings.TrimSpace(v); k {
		case "SSID":
			l.Name = plain(v)
		case "freq":
			l.MHz = whole(v)
		case "signal":
			l.Signal = whole(v)
		}
	}
	if l.at == "" {
		return Link{}
	}
	return l
}

var (
	priority = regexp.MustCompile(`(?m)^[ \t]*priority=.*\n`)
	ending   = regexp.MustCompile(`[ \t]*\}[ \t]*\n?$`)
)

// prefer has the network with this name be joined before the others that are known. Within a network, the lower band
// stays the first where low made it so.
func prefer(file, name string) string {
	id := Choice{Name: name}
	return blocks.ReplaceAllStringFunc(file, func(b string) string {
		b = priority.ReplaceAllString(b, "")
		n := 0
		if strings.Contains(b, "freq_list=") {
			n++
		}
		if id.in(b) {
			n += 2
		}
		if n == 0 {
			return b
		}
		return strings.TrimRight(ending.ReplaceAllString(b, ""), "\n") + "\n priority=" + strconv.Itoa(n) + "\n}\n"
	})
}

// gateway reads the router's address from /proc/net/route, where it is written backwards.
func gateway(table, card string) string {
	for _, l := range strings.Split(table, "\n") {
		f := strings.Fields(l)
		if len(f) < 3 || f[0] != card || f[1] != "00000000" {
			continue
		}
		if n, err := strconv.ParseUint(f[2], 16, 32); err == nil && n != 0 {
			return netip.AddrFrom4([4]byte{byte(n), byte(n >> 8), byte(n >> 16), byte(n >> 24)}).String()
		}
	}
	return ""
}
