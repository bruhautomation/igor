package setup

import (
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/netip"
	"sync"
	"time"
)

//go:embed page.html
var page []byte

// Handler is the page a phone gets. Whatever else it asks for leads there: that is how phones notice that a network
// wants something of them, and open the page by themselves.
func (s *Setup) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("GET /setup/state", func(w http.ResponseWriter, _ *http.Request) {
		s.mu.Lock()
		s.here = time.Now()
		s.mu.Unlock()
		is, near := s.Now()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{"name": is.Network, "trouble": is.Trouble, "phase": is.Phase, "near": near})
	})
	mux.HandleFunc("POST /setup/look", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Igor") == "" {
			http.Error(w, "no", http.StatusBadRequest)
		} else if !s.Look() {
			http.Error(w, "It is busy with a network already.", http.StatusConflict)
		}
	})
	mux.HandleFunc("POST /setup/join", func(w http.ResponseWriter, r *http.Request) {
		var c Choice
		if r.Header.Get("X-Igor") == "" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&c) != nil {
			http.Error(w, "no", http.StatusBadRequest)
			return
		}
		_, near := s.Now()
		c.SAE = false
		for _, n := range near {
			c.SAE = c.SAE || n.Name == c.Name && n.SAE
		}
		if err := c.Good(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if !s.Join(c) {
			http.Error(w, "It is trying a network already.", http.StatusConflict)
		}
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if host := "http://" + r.Host; host != s.Page || r.Method == http.MethodGet && r.URL.Path != "/" && r.URL.Path != "/setup/state" {
			http.Redirect(w, r, s.Page+"/", http.StatusFound)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// leases are the addresses that were given out: the same one to who asks again.
type leases struct {
	ip netip.Addr
	mu sync.Mutex
	of map[string]byte
	n  byte
}

const first, places = 10, 100

func (l *leases) place(mac string) byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	p, ok := l.of[mac]
	if !ok {
		p = first + l.n%places
		for m, o := range l.of { // the oldest one has to go
			if o == p {
				delete(l.of, m)
			}
		}
		l.n = (l.n + 1) % places
		l.of[mac] = p
	}
	return p
}

// answer is what a DHCP server says (RFC 2131), or nil.
func (l *leases) answer(q []byte) []byte {
	if len(q) < 244 || q[0] != 1 || q[2] != 6 || binary.BigEndian.Uint32(q[236:]) != 0x63825363 {
		return nil
	}
	var kind byte
	var want, server []byte
	for o := q[240:]; len(o) > 1 && o[0] != 255; {
		if o[0] == 0 {
			o = o[1:]
			continue
		}
		n := int(o[1])
		if len(o) < 2+n {
			break
		}
		switch v := o[2 : 2+n]; {
		case o[0] == 53 && n == 1:
			kind = v[0]
		case o[0] == 50 && n == 4:
			want = v
		case o[0] == 54 && n == 4:
			server = v
		}
		o = o[2+n:]
	}
	me := l.ip.As4()
	give := me
	give[3] = l.place(string(q[28:34]))
	var say byte
	switch kind {
	case 1: // discover: offer
		say = 2
	case 3: // request: yes, or no when it wants another address
		if server != nil && string(server) != string(me[:]) {
			return nil
		}
		if want == nil {
			want = q[12:16]
		}
		if say = 5; string(want) != string(give[:]) {
			say = 6
		}
	default:
		return nil
	}
	r := make([]byte, 240, 300)
	r[0], r[1], r[2] = 2, 1, 6
	copy(r[4:8], q[4:8])     // which question
	copy(r[10:12], q[10:12]) // the flags
	if say != 6 {
		copy(r[16:20], give[:])
	}
	copy(r[20:24], me[:])
	copy(r[28:44], q[28:44])
	copy(r[236:240], q[236:240])
	r = append(r, 53, 1, say, 54, 4, me[0], me[1], me[2], me[3])
	if say != 6 {
		r = append(r, 51, 4, 0, 0, 2, 88, 1, 4, 255, 255, 255, 0) // for ten minutes
		r = append(r, 3, 4, me[0], me[1], me[2], me[3], 6, 4, me[0], me[1], me[2], me[3])
	}
	r = append(r, 255)
	for len(r) < 300 {
		r = append(r, 0)
	}
	return r
}

// named answers a question for a name: with the device's address, or that there is none of that kind.
func named(q []byte, ip netip.Addr) []byte {
	if len(q) < 17 || q[2]&0xf8 != 0 || binary.BigEndian.Uint16(q[4:]) != 1 {
		return nil
	}
	end := 12
	for end < len(q) && q[end] != 0 {
		if q[end] > 63 {
			return nil
		}
		end += int(q[end]) + 1
	}
	if end += 5; end > len(q) {
		return nil
	}
	r := append([]byte{q[0], q[1], 0x84 | q[2]&1, 0x80, 0, 1, 0, 0, 0, 0, 0, 0}, q[12:end]...)
	if binary.BigEndian.Uint32(q[end-4:]) == 1<<16|1 { // an IPv4 address
		a := ip.As4()
		r[7] = 1
		r = append(r, 0xc0, 12, 0, 1, 0, 1, 0, 0, 0, 10, 0, 4, a[0], a[1], a[2], a[3])
	}
	return r
}
