package ha

import (
	"io"
	"strings"

	"github.com/libp2p/zeroconf/v2"
	"github.com/ygelfand/go-esphome-device/mdns"

	"github.com/bruhautomation/openigor/internal/lan"
)

type ender struct{ *zeroconf.Server }

func (e ender) Close() error { e.Shutdown(); return nil }

// advertise says on the network that the device is there. The library asks the system for the interfaces to
// say it on, so where that is not told, the same words are said on those that are known otherwise.
func advertise(c mdns.Config) (io.Closer, error) {
	if lan.Announce != nil {
		return lan.Announce(mdns.Service, c.Name, c.Port, words(c))
	}
	if !lan.Told() {
		return mdns.Advertise(c)
	}
	s, err := zeroconf.RegisterProxy(c.Name, mdns.Service, mdns.Domain, c.Port, c.Name, lan.Addresses(), words(c), lan.Links())
	if err != nil {
		return nil, err
	}
	return ender{s}, nil
}

// words is what Home Assistant reads there.
func words(c mdns.Config) (out []string) {
	add := func(k, v string) {
		if v != "" {
			out = append(out, k+"="+v)
		}
	}
	add("friendly_name", c.FriendlyName)
	add("version", c.Version)
	add("mac", strings.ToLower(strings.NewReplacer(":", "", "-", "").Replace(c.MACAddress)))
	add("platform", c.Platform)
	add("board", c.Board)
	add("network", c.Network)
	if c.Encrypted {
		add("api_encryption", mdns.NoiseEncryption)
		return out
	}
	add("api_encryption_supported", mdns.NoiseEncryption)
	if c.Provisionable {
		add("api_provisioning", "zero-psk")
	}
	return out
}
