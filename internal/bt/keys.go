package bt

import (
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// Key is what two devices keep of each other after pairing.
type Key struct {
	Name string `json:"name,omitempty"`
	// Low Energy: the key itself, and how the other side finds its own copy of it.
	Low  []byte `json:"low,omitempty"`
	Mark uint16 `json:"mark,omitempty"`
	Salt []byte `json:"salt,omitempty"`
	// The older kind, for sound.
	Classic []byte `json:"classic,omitempty"`
	Sort    byte   `json:"sort,omitempty"`
	Used    int64  `json:"used,omitempty"` // when it was last connected
}

// Keys keeps pairings.
type Keys interface {
	Own() Addr // the address this device made up for itself: others know it by that
	Get(Addr) (Key, bool)
	Put(Addr, Key)
	Drop(Addr)
	All() map[Addr]Key
}

// Memory keeps them until the program ends, or in a file when it has one.
type Memory struct {
	path string
	mu   sync.Mutex
	own  Addr
	all  map[Addr]Key
}

type kept struct {
	Own string         `json:"own"`
	All map[string]Key `json:"paired"`
}

// Kept is a Memory in a file that only this program can read.
func Kept(folder string) *Memory {
	m := &Memory{path: filepath.Join(folder, "bluetooth.json"), all: map[Addr]Key{}}
	var k kept
	if b, err := os.ReadFile(m.path); err == nil && json.Unmarshal(b, &k) == nil {
		m.own, _ = ParseAddr(k.Own)
		for s, v := range k.All {
			if a, err := ParseAddr(s); err == nil {
				m.all[a] = v
			}
		}
	}
	return m
}

func (m *Memory) Own() Addr {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.own == (Addr{}) {
		_, _ = rand.Read(m.own[:])
		m.own[0] |= 0xc0 // the kind that stays the same
		m.save()
	}
	return m.own
}

func (m *Memory) Get(a Addr) (Key, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k, ok := m.all[a]
	return k, ok
}

func (m *Memory) Put(a Addr, k Key) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.all == nil {
		m.all = map[Addr]Key{}
	}
	m.all[a] = k
	m.save()
}

func (m *Memory) Drop(a Addr) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.all, a)
	m.save()
}

func (m *Memory) All() map[Addr]Key {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[Addr]Key, len(m.all))
	for a, k := range m.all {
		out[a] = k
	}
	return out
}

func (m *Memory) save() {
	if m.path == "" {
		return
	}
	k := kept{Own: m.own.String(), All: map[string]Key{}}
	for a, v := range m.all {
		k.All[a.String()] = v
	}
	b, err := json.MarshalIndent(k, "", " ")
	if err != nil {
		return
	}
	if os.WriteFile(m.path+".new", b, 0o600) == nil {
		_ = os.Rename(m.path+".new", m.path)
	}
}

// Paired lists who is paired for sound, the last used first.
func Paired(k Keys) (out []Addr) {
	all := k.All()
	for a, v := range all {
		if len(v.Classic) > 0 {
			out = append(out, a)
		}
	}
	slices.SortFunc(out, func(a, b Addr) int {
		if d := all[b].Used - all[a].Used; d != 0 {
			if d > 0 {
				return 1
			}
			return -1
		}
		return strings.Compare(a.String(), b.String())
	})
	return out
}

// Knows says whether a device is paired.
func (h *Host) Knows(a Addr) bool { _, ok := h.keys.Get(a); return ok }

// Forget ends a pairing.
func (h *Host) Forget(a Addr) { h.keys.Drop(a) }
