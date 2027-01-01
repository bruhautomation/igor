package panel

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bruhautomation/igor/internal/web"
)

// Home Assistant finds a device by what that says on the network. Some networks do not pass that on, and then a new
// device stays unseen, and one that got another address is looked for at the old one. So a device that nobody
// connects to says here where it is. A new one then waits for being added. To one it knows, Home Assistant is sent,
// but only when it proves that it is of this house: anybody could say that they are it.

// Knocks are the devices that did.
type Knocks struct {
	mu   sync.Mutex
	all  map[string]knock     // by MAC address, bare
	once map[string]time.Time // what was given out to prove with
}

type knock struct {
	New
	at   time.Time
	sent time.Time // when Home Assistant was sent there last
}

const (
	lasts   = 15 * time.Minute // a device says it more often than that
	again   = 2 * time.Minute
	callers = 50
)

// heard keeps it, and says whether Home Assistant may be sent there now.
func (k *Knocks) heard(n New) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	now := time.Now()
	for id, o := range k.all {
		if now.Sub(o.at) > lasts {
			delete(k.all, id)
		}
	}
	was, ok := k.all[n.ID]
	if !ok && len(k.all) >= callers {
		return false
	}
	if k.all == nil {
		k.all = map[string]knock{}
	}
	is := knock{n, now, was.sent}
	may := now.Sub(was.sent) > again || was.Address != n.Address && now.Sub(was.sent) > 10*time.Second
	if may {
		is.sent = now
	}
	k.all[n.ID] = is
	return may
}

// give is something to prove with, good for one time.
func (k *Knocks) give() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	s := hex.EncodeToString(b)
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.once == nil || len(k.once) > 1000 {
		k.once = map[string]time.Time{}
	}
	for o, t := range k.once {
		if time.Since(t) > time.Minute {
			delete(k.once, o)
		}
	}
	k.once[s] = time.Now()
	return s
}

func (k *Knocks) take(s string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	t, ok := k.once[s]
	delete(k.once, s)
	return ok && time.Since(t) < time.Minute
}

// near are those of the last minutes.
func (k *Knocks) near() (out []New) {
	if k == nil {
		return nil
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	for _, o := range k.all {
		if time.Since(o.at) < lasts {
			out = append(out, o.New)
		}
	}
	slices.SortFunc(out, func(a, b New) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// from is the address a device may say it has: the one it asks from. Where Docker stands between, every question
// comes from Docker's own address, and the device's word has to do.
func from(remote, says string) (string, bool) {
	r, err := netip.ParseAddrPort(remote)
	if err != nil {
		return "", false
	}
	at := r.Addr().Unmap()
	if at.IsLoopback() || netip.MustParsePrefix("172.30.32.0/23").Contains(at) {
		a, err := netip.ParseAddr(says)
		if err != nil {
			return "", false
		}
		at = a.Unmap()
	}
	if !at.Is4() || at.IsLoopback() || at.IsUnspecified() || at.IsMulticast() || at.IsLinkLocalUnicast() {
		return "", false
	}
	return at.String(), true
}

// Here is where the devices say it. back is House.Return.
func (p *Panel) Here(k *Knocks, back func(ctx context.Context, n New, proved bool) (bool, error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			answer(w, map[string]string{"once": k.give()})
			return
		}
		var q web.Knock
		if r.Method != http.MethodPost || r.Header.Get("X-Igor") == "" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 2000)).Decode(&q) != nil {
			http.Error(w, "no", http.StatusBadRequest)
			return
		}
		at, ok := from(r.RemoteAddr, q.Address)
		mac, err := net.ParseMAC(q.MAC)
		if !ok || err != nil || len(mac) != 6 || len(q.Name) > 100 || len(q.Model) > 100 {
			http.Error(w, "no", http.StatusBadRequest)
			return
		}
		p.mu.Lock()
		key := p.kept.Kin
		p.mu.Unlock()
		proved := k.take(q.Once) && q.Address == at && q.Proved(key)
		n := New{ID: bare(mac.String()), Name: q.Name, Model: q.Model, Address: at}
		may := k.heard(n)
		ctx, done := context.WithTimeout(context.WithoutCancel(r.Context()), 40*time.Second)
		defer done()
		is := web.Known
		if may {
			known, err := back(ctx, n, proved)
			if err != nil {
				slog.Warn("A device said where it is, and Home Assistant did not get there", "device", n.Name, "at", at, "err", err)
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			if !known {
				is = web.Unknown
			}
		} else {
			is = web.Later
		}
		answer(w, map[string]string{"is": is})
	})
}

// esphome are the entries in Home Assistant that a device of Igor's can belong to.
func (t *talk) esphome() (map[string]bool, error) {
	var all []struct {
		ID string `json:"entry_id"`
	}
	if err := t.ask("config_entries/get", map[string]any{"domain": "esphome"}, false, &all); err != nil {
		return nil, err
	}
	is := map[string]bool{}
	for _, e := range all {
		is[e.ID] = true
	}
	return is, nil
}

// Return sends Home Assistant to a device that it knows and is not connected to, when that proved who it is. It is
// false for one that Home Assistant does not know.
func (h House) Return(ctx context.Context, n New, proved bool) (bool, error) {
	t, err := h.call(ctx)
	if err != nil {
		return false, err
	}
	defer t.c.Close()
	ours, err := t.esphome()
	if err != nil {
		return false, err
	}
	var devices []registered
	if err := t.ask("config/device_registry/list", nil, false, &devices); err != nil {
		return false, err
	}
	entry := ""
	for _, d := range devices {
		if d.has(n.ID) {
			for _, e := range d.Entries {
				if ours[e] {
					entry = e
				}
			}
		}
	}
	if entry == "" || !proved {
		return entry != "", nil
	}
	// Adding it once more by its address is how Home Assistant learns another one: it goes there, sees by the
	// key which device it is, and keeps the rest.
	s, err := h.post(ctx, "/config/config_entries/flow", map[string]any{"handler": "esphome"})
	if err == nil && s.Type == "form" {
		s, err = h.post(ctx, "/config/config_entries/flow/"+s.Flow, map[string]any{"host": n.Address, "port": 6053})
	}
	if err == nil && s.Step == keyStep {
		var k string
		if k, err = h.Key(ctx, entry); err == nil {
			s, err = h.post(ctx, "/config/config_entries/flow/"+s.Flow, map[string]any{"noise_psk": k})
		}
	}
	if err != nil {
		h.drop(ctx, s.Flow)
		return true, err
	}
	if s.Type != "abort" || !strings.HasPrefix(s.Reason, "already_configured") {
		h.drop(ctx, s.Flow)
		return true, errors.New("Home Assistant did not reach it there")
	}
	// With the address it had, nothing has changed for Home Assistant, which may wait for a while yet.
	if _, err := h.post(ctx, "/config/config_entries/entry/"+entry+"/reload", map[string]any{}); err != nil {
		slog.Info("Home Assistant connects again when it likes", "device", n.Name, "err", err)
	}
	slog.Info("Home Assistant was told where a device is", "device", n.Name, "at", n.Address)
	return true, nil
}

// drop ends what was begun in Home Assistant, so that nothing is left waiting there.
func (h House) drop(ctx context.Context, flow string) {
	if flow == "" {
		return
	}
	q, err := http.NewRequestWithContext(ctx, http.MethodDelete, h.REST+"/config/config_entries/flow/"+flow, nil)
	if err != nil {
		return
	}
	q.Header.Set("Authorization", "Bearer "+h.Token)
	if resp, err := http.DefaultClient.Do(q); err == nil {
		resp.Body.Close()
	}
}

func (d registered) has(mac string) bool {
	return slices.ContainsFunc(d.Connections, func(c []string) bool { return len(c) == 2 && c[0] == "mac" && bare(c[1]) == mac })
}
