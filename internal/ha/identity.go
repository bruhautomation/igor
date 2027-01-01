package ha

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"

	esphome "github.com/ygelfand/go-esphome-device"

	"github.com/bruhautomation/openigor/internal/lan"
	"github.com/bruhautomation/openigor/internal/settings"
)

// Identity is who this device is to Home Assistant. It never changes by itself: with another one Home
// Assistant would take it for another device.
type Identity struct {
	Node string `json:"node"` // the name on the network
	MAC  string `json:"mac"`
	Key  string `json:"key"` // "" until Home Assistant has set one
	// What it is called until somebody names it: its model and the end of its address, so that two of a kind can be
	// told apart. "" for one that was there before this, which stays what it was.
	First string `json:"first,omitempty"`

	path string
	mu   sync.Mutex
}

// WhoAmI reads the identity kept in dir, or makes one, for a device of this model. mac says the address of its
// Wi-Fi, and is asked only when there is no identity yet; "" when it does not know.
func WhoAmI(dir, model string, mac func() string) (*Identity, error) {
	id := &Identity{path: filepath.Join(dir, "identity.json")}
	if b, err := os.ReadFile(id.path); err == nil {
		if err := json.Unmarshal(b, id); err != nil {
			return nil, err
		}
	}
	if id.MAC == "" && mac != nil {
		if a, err := net.ParseMAC(mac()); err == nil && len(a) == 6 {
			id.MAC = strings.ToUpper(a.String())
		}
	}
	if id.MAC == "" {
		var all []net.Interface
		if !lan.Told() { // what is told has no hardware addresses
			all, _ = net.Interfaces()
		}
		for _, i := range all {
			if len(i.HardwareAddr) == 6 && i.Flags&net.FlagLoopback == 0 {
				id.MAC = strings.ToUpper(i.HardwareAddr.String())
				break
			}
		}
		if id.MAC == "" {
			b := make([]byte, 6)
			_, _ = rand.Read(b)
			b[0] = b[0]&^1 | 2 // one of its own making
			id.MAC = strings.ToUpper(net.HardwareAddr(b).String())
		}
	}
	if id.Node == "" {
		end := strings.ReplaceAll(id.MAC, ":", "")[6:]
		id.Node = strings.Trim(strings.Trim(cut(Slug(model), 24), "-")+"-"+strings.ToLower(end), "-")
		id.First = FirstName(model, id.MAC)
	}
	return id, id.save()
}

// FirstName is what a device of this model is called until somebody names it: two of a kind have different addresses.
func FirstName(model, mac string) string {
	end := strings.ToUpper(strings.ReplaceAll(mac, ":", ""))
	return strings.TrimSpace(model + " " + end[max(len(end)-4, 0):])
}

func cut(s string, n int) string { return s[:min(len(s), n)] }

// Slug is a name as the network takes it.
func Slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else if b.Len() > 0 && !strings.HasSuffix(b.String(), "-") {
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

func (id *Identity) save() error {
	b, err := json.Marshal(id)
	if err != nil {
		return err
	}
	return settings.Write(id.path, b)
}

func (id *Identity) key() *esphome.PSK {
	id.mu.Lock()
	defer id.mu.Unlock()
	if id.Key == "" {
		return esphome.Unprovisioned()
	}
	k, err := esphome.ParsePSK(id.Key)
	if err != nil {
		return esphome.Unprovisioned()
	}
	return &k
}

// Paired says whether a Home Assistant has added the device.
func (id *Identity) Paired() bool { id.mu.Lock(); defer id.mu.Unlock(); return id.Key != "" }

func (id *Identity) take(k esphome.PSK) error {
	id.mu.Lock()
	defer id.mu.Unlock()
	if id.Key != "" {
		return fmt.Errorf("this device belongs to a Home Assistant already")
	}
	id.Key = k.String()
	return id.save()
}

// forget lets go of the Home Assistant that added the device, so that one can add it afresh.
func (id *Identity) forget() error {
	id.mu.Lock()
	defer id.mu.Unlock()
	was := id.Key
	id.Key = ""
	if err := id.save(); err != nil {
		id.Key = was
		return err
	}
	return nil
}
