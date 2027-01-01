// Package kin is how the devices of one house talk to each other, without anything in between: which of
// those that heard the wake word answers, and the intercom. Home Assistant's panel tells them who the
// others are and gives them a key; what does not come with that key is not looked at.
package kin

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bruhautomation/igor/internal/settings"
)

// Port is where they listen.
const Port = 6054

// Peer is another device.
type Peer struct {
	ID      string `json:"id"` // its name on the network
	Name    string `json:"name"`
	Room    string `json:"room,omitempty"`
	Address string `json:"address"`
	Mic     bool   `json:"mic,omitempty"`
	Speaker bool   `json:"speaker,omitempty"`
}

// House is what the panel tells every device.
type House struct {
	Key   string `json:"key"`
	Peers []Peer `json:"peers"`
}

// What a message is.
const (
	claim   = iota + 1 // I heard the wake word this well
	taken              // I answer
	invite             // will you talk?
	accept             // yes
	refuse             // no, and why
	sound              // 20 ms of it
	bye                // it is over
	silence            // I am still there, my microphone is off
	clarity            // how clearly somebody is heard here; one that does not know it lets it be
)

const mark = "igor1"

// Kin is this device among the others.
type Kin struct {
	ID   string
	Call *Call

	dir   string
	conn  *net.UDPConn
	mu    sync.Mutex
	house House
	seal  cipher.AEAD
	seen  map[string]*heard
	last  uint64

	claims map[string]bid
	wait   time.Duration
	Tell   func() // who there is has changed
}

type bid struct {
	score float64
	taken bool
	at    time.Time
}

// heard keeps a message from being taken twice.
type heard struct {
	top  uint64
	past [256]uint64
	n    int
}

func (h *heard) fresh(v uint64) bool {
	if v+uint64(3*time.Second) < h.top || slices.Contains(h.past[:], v) {
		return false
	}
	h.past[h.n%len(h.past)] = v
	h.n++
	h.top = max(h.top, v)
	return true
}

// Open reads what was told last time and listens at the address, such as ":6054".
func Open(dir, id, at string) (*Kin, error) {
	k := &Kin{ID: id, dir: dir, seen: map[string]*heard{}, claims: map[string]bid{}, wait: 260 * time.Millisecond}
	k.Call = &Call{kin: k}
	if b, err := os.ReadFile(k.path()); err == nil {
		var h House
		if json.Unmarshal(b, &h) == nil {
			_ = k.take(h)
		}
	}
	a, err := net.ResolveUDPAddr("udp4", at)
	if err != nil {
		return k, err
	}
	k.conn, err = net.ListenUDP("udp4", a)
	return k, err
}

func (k *Kin) path() string { return filepath.Join(k.dir, "house.json") }

func (k *Kin) take(h House) error {
	key, err := hex.DecodeString(h.Key)
	if err != nil || len(key) != 32 {
		return errors.New("the key is not one")
	}
	b, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	g, err := cipher.NewGCM(b)
	if err != nil {
		return err
	}
	if len(h.Peers) > 64 {
		return errors.New("too many devices")
	}
	h.Peers = slices.DeleteFunc(slices.Clone(h.Peers), func(p Peer) bool {
		_, err := netip.ParseAddrPort(at(p.Address))
		return p.ID == "" || p.ID == k.ID || err != nil
	})
	k.mu.Lock()
	k.house, k.seal = h, g
	k.mu.Unlock()
	return nil
}

// at adds the port to an address that has none.
func at(address string) string {
	if _, _, err := net.SplitHostPort(address); err == nil {
		return address
	}
	return net.JoinHostPort(address, "6054")
}

// Told takes what the panel says, and keeps it.
func (k *Kin) Told(h House) error {
	old, _ := json.Marshal(k.now())
	if err := k.take(h); err != nil {
		return err
	}
	b, _ := json.Marshal(k.now())
	if string(b) == string(old) {
		return nil
	}
	if k.Tell != nil {
		k.Tell()
	}
	return settings.Write(k.path(), b)
}

// Key is what the devices of the house share, or "".
func (k *Kin) Key() string { return k.now().Key }

func (k *Kin) now() House { k.mu.Lock(); defer k.mu.Unlock(); return k.house }

// Peers are the others, by name.
func (k *Kin) Peers() []Peer {
	p := slices.Clone(k.now().Peers)
	slices.SortFunc(p, func(a, b Peer) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return p
}

// Peer finds one by its id, its name or its room.
func (k *Kin) Peer(who string) (Peer, bool) {
	who = strings.TrimSpace(who)
	for _, by := range []func(Peer) string{func(p Peer) string { return p.ID }, func(p Peer) string { return p.Name }, func(p Peer) string { return p.Room }} {
		for _, p := range k.Peers() {
			if who != "" && strings.EqualFold(by(p), who) {
				return p, true
			}
		}
	}
	return Peer{}, false
}

// send says something to one of them. What it looks like: a nonce, then sealed: what it is, when, who,
// and the rest.
func (k *Kin) send(to Peer, what byte, body []byte) {
	k.mu.Lock()
	seal := k.seal
	k.last = max(k.last+1, uint64(time.Now().UnixNano()))
	when := k.last
	k.mu.Unlock()
	if seal == nil || k.conn == nil {
		return
	}
	a, err := netip.ParseAddrPort(at(to.Address))
	if err != nil {
		return
	}
	in := make([]byte, 0, 10+len(k.ID)+len(body))
	in = append(in, what)
	in = binary.BigEndian.AppendUint64(in, when)
	in = append(in, byte(len(k.ID)))
	in = append(append(in, k.ID...), body...)
	out := make([]byte, 12, 12+len(in)+16)
	if _, err := rand.Read(out); err != nil {
		return
	}
	_, _ = k.conn.WriteToUDPAddrPort(seal.Seal(out, out, in, []byte(mark+to.ID)), a)
}

// Run hears the others until ctx is done.
func (k *Kin) Run(ctx context.Context) {
	if k.conn == nil {
		return
	}
	go k.Call.run(ctx)
	go func() { <-ctx.Done(); _ = k.conn.Close() }()
	b := make([]byte, 2048)
	for ctx.Err() == nil {
		n, from, err := k.conn.ReadFromUDPAddrPort(b)
		if err != nil {
			if ctx.Err() == nil {
				slog.Warn("The other devices are not heard", "err", err)
				time.Sleep(time.Second)
			}
			continue
		}
		k.hear(b[:n], from)
	}
}

func (k *Kin) hear(b []byte, from netip.AddrPort) {
	k.mu.Lock()
	seal := k.seal
	k.mu.Unlock()
	if seal == nil || len(b) < 12+16+10 {
		return
	}
	in, err := seal.Open(nil, b[:12], b[12:], []byte(mark+k.ID))
	if err != nil || len(in) < 10 || len(in) < 10+int(in[9]) {
		return
	}
	what, when, id, body := in[0], binary.BigEndian.Uint64(in[1:]), string(in[10:10+in[9]]), in[10+int(in[9]):]
	// An old one, sent again by somebody who recorded it, is no use to them.
	if d := time.Since(time.Unix(0, int64(when))); d > 2*time.Minute || d < -2*time.Minute {
		return
	}
	k.mu.Lock()
	i := slices.IndexFunc(k.house.Peers, func(p Peer) bool { return p.ID == id })
	if i < 0 {
		k.mu.Unlock()
		return
	}
	h := k.seen[id]
	if h == nil {
		h = &heard{}
		k.seen[id] = h
	}
	if !h.fresh(when) {
		k.mu.Unlock()
		return
	}
	// The network may have given it another address since the panel looked.
	if a := netip.AddrPortFrom(from.Addr().Unmap(), from.Port()); at(k.house.Peers[i].Address) != a.String() {
		k.house.Peers = slices.Clone(k.house.Peers)
		k.house.Peers[i].Address = a.String()
	}
	p := k.house.Peers[i]
	switch what {
	case claim:
		if len(body) >= 8 {
			k.claims[id] = bid{score: math.Float64frombits(binary.BigEndian.Uint64(body)), at: time.Now()}
		}
	case taken:
		k.claims[id] = bid{taken: true, at: time.Now()}
	}
	k.mu.Unlock()
	if what >= invite {
		k.Call.hear(p, what, body)
	}
}

// Claim says to the others that this one heard the wake word, and how well: the word's loudness over the
// room's, in decibels. The channel says whether this one answers. It is nil when there is nobody to ask.
func (k *Kin) Claim(score float64) <-chan bool {
	var others []Peer
	for _, p := range k.Peers() {
		if p.Mic {
			others = append(others, p)
		}
	}
	if len(others) == 0 || k.conn == nil {
		return nil
	}
	b := binary.BigEndian.AppendUint64(nil, math.Float64bits(score))
	tell := func(what byte, b []byte) {
		for _, p := range others {
			k.send(p, what, b)
		}
	}
	out := make(chan bool, 1)
	began := time.Now()
	go func() {
		tell(claim, b)
		time.Sleep(40 * time.Millisecond) // the network loses one now and then
		tell(claim, b)
		time.Sleep(k.wait - 40*time.Millisecond)
		best, who := true, ""
		k.mu.Lock()
		for id, c := range k.claims {
			if c.at.Before(began.Add(-1500 * time.Millisecond)) {
				delete(k.claims, id)
			} else if c.taken || c.score > score || c.score == score && id < k.ID {
				best, who = false, id
			}
		}
		k.mu.Unlock()
		if best {
			tell(taken, nil)
			tell(taken, nil)
		}
		slog.Info("Several may have heard it", "answers", best, "score", math.Round(score*10)/10, "other", who)
		out <- best
	}()
	return out
}
