package web

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// Held is how long a button is held to show that the device is one's own, and Waits how long there is time
// for it. A plain press would not do: somebody else on the network could wait for one that means something else.
const (
	Held  = 5 * time.Second
	Waits = 2 * time.Minute
)

// Press is a device without a screen waiting for somebody to hold one of its buttons.
type Press struct {
	Show func(on bool) // lights up while it waits

	mu    sync.Mutex
	until time.Time
	done  bool
	off   *time.Timer
}

// ask begins to wait, or goes on.
func (p *Press) ask() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if time.Now().Before(p.until) {
		return
	}
	p.done, p.until = false, time.Now().Add(Waits)
	if p.off != nil {
		p.off.Stop()
	}
	p.off = time.AfterFunc(Waits, func() { p.Show(false) })
	p.Show(true)
}

// Waiting says whether it does.
func (p *Press) Waiting() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return time.Now().Before(p.until)
}

// Pressed is somebody having held a button long enough. It says whether that was asked for.
func (p *Press) Pressed() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !time.Now().Before(p.until) {
		return false
	}
	p.until, p.done = time.Time{}, true
	p.off.Stop()
	p.Show(false)
	return true
}

func (p *Press) state() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case time.Now().Before(p.until):
		return "waiting"
	case p.done:
		return "done"
	}
	return "over"
}

// Mine is how somebody without the code shows that the device is theirs: by the code on its screen, or by
// holding a button, which has it forget Home Assistant at once.
type Mine struct {
	How   string `json:"how"`             // code or button
	State string `json:"state,omitempty"` // of the button: waiting, done or over
}

func (s *Server) mine(w http.ResponseWriter, r *http.Request) {
	m := Mine{How: "code"}
	if s.Press != nil {
		if r.Method == http.MethodPost {
			s.Press.ask()
		}
		m = Mine{How: "button", State: s.Press.state()}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(m)
}
