// Package lan is what the program knows of the network it is on. A system of our own simply says. One that
// only lets this program be its guest may not: Android gives an app no list of its interfaces and no name
// servers. There, what it is told holds.
package lan

import (
	"context"
	"errors"
	"io"
	"net"
	"runtime"
	"slices"
	"sync/atomic"
	"time"
)

// Link is one connection to a network.
type Link struct {
	Name  string   `json:"name"`
	Index int      `json:"index"`
	IPs   []string `json:"ips"`
}

// Net is what somebody else says the network is like.
type Net struct {
	Links []Link   `json:"links"`
	Names []string `json:"names"` // the servers that know the internet's names
}

var told atomic.Pointer[Net]

// Finds is set where the system looks names up by itself for any program, those ending in .local too. Apple's
// do, and an app that sent such a question itself would need a permit from Apple.
var Finds = runtime.GOOS == "darwin" || runtime.GOOS == "ios"

// Announce, when it is set, has somebody else say on the network that there is a service here, until what it
// gives is closed. Apple's systems do that only themselves.
var Announce func(kind, name string, port int, text []string) (io.Closer, error)

// Tell has everything here go by n from now on.
func Tell(n Net) {
	if told.Swap(&n) == nil && !Finds {
		var turn atomic.Uint32
		net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			names := told.Load().Names
			if len(names) == 0 {
				return nil, errors.New("there is no network")
			}
			d := net.Dialer{Timeout: 4 * time.Second}
			return d.DialContext(ctx, network, net.JoinHostPort(names[int(turn.Add(1)-1)%len(names)], "53"))
		}}
	}
}

// Told says whether it goes by what it was told.
func Told() bool { return told.Load() != nil }

// Links are the interfaces to say something on, or nil where the system lists them itself.
func Links() (out []net.Interface) {
	n := told.Load()
	if n == nil {
		return nil
	}
	for _, l := range n.Links {
		out = append(out, net.Interface{Index: l.Index, Name: l.Name, MTU: 1500, Flags: net.FlagUp | net.FlagMulticast | net.FlagBroadcast})
	}
	return out
}

// Addresses are the device's own.
func Addresses() (out []string) {
	add := func(ip net.IP) {
		if s := ip.String(); ip.To4() != nil && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	if n := told.Load(); n != nil {
		for _, l := range n.Links {
			for _, s := range l.IPs {
				if ip := net.ParseIP(s); ip != nil {
					add(ip)
				}
			}
		}
		return out
	}
	all, _ := net.InterfaceAddrs()
	for _, a := range all {
		if n, ok := a.(*net.IPNet); ok {
			add(n.IP)
		}
	}
	return out
}
