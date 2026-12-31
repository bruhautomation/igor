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

	"github.com/bruhautomation/openigor/internal/settings"
)

// Identity is who this device is to Home Assistant. It never changes by itself: with another one Home
// Assistant would take it for another device.
type Identity struct {
	Node string `json:"node"` // the name on the network
	MAC  string `json:"mac"`
	Key  string `json:"key"` // "" until Home Assistant has set one

	path string
	mu   sync.Mutex
}

// WhoAmI reads the identity kept in dir, or makes one.
func WhoAmI(dir, name string) (*Identity, error) {
	id := &Identity{path: filepath.Join(dir, "identity.json")}
	if b, err := os.ReadFile(id.path); err == nil {
		if err := json.Unmarshal(b, id); err != nil {
			return nil, err
		}
	}
	if id.MAC == "" {
		all, _ := net.Interfaces()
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
		end := strings.ToLower(strings.ReplaceAll(id.MAC, ":", ""))[6:]
		id.Node = strings.Trim(cut(Slug(name), 24)+"-"+end, "-")
	}
	return id, id.save()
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
