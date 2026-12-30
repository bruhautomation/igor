package lan

import (
	"context"
	"net"
	"slices"
	"testing"
	"time"
)

func TestTold(t *testing.T) {
	was, wasNames := told.Load(), net.DefaultResolver
	defer func() { told.Store(was); net.DefaultResolver = wasNames }()
	if Links() != nil || Told() {
		t.Error("it was told nothing")
	}
	Tell(Net{Links: []Link{{Name: "wlan0", Index: 7, IPs: []string{"192.0.2.7", "fe80::1", "169.254.3.4", "nonsense"}}, {Name: "lo", Index: 1, IPs: []string{"127.0.0.1"}}}})
	if a := Addresses(); !slices.Equal(a, []string{"192.0.2.7"}) {
		t.Errorf("its addresses are %v", a)
	}
	if l := Links(); len(l) != 2 || l[0].Index != 7 || l[0].Flags&net.FlagMulticast == 0 {
		t.Errorf("its links are %v", l)
	}
	ctx, done := context.WithTimeout(context.Background(), time.Second)
	defer done()
	if _, err := net.DefaultResolver.LookupHost(ctx, "somewhere.example.com"); err == nil {
		t.Error("without a name server nothing has an address")
	}
}

// The servers take turns, so that one that is down does not leave the device without names.
func TestNames(t *testing.T) {
	was, wasNames := told.Load(), net.DefaultResolver
	defer func() { told.Store(was); net.DefaultResolver = wasNames }()
	Tell(Net{Names: []string{"192.0.2.1", "192.0.2.2"}})
	seen := map[string]bool{}
	for range 2 {
		c, err := net.DefaultResolver.Dial(context.Background(), "udp", "127.0.0.1:53")
		if err != nil {
			t.Skip("no network here: ", err)
		}
		seen[c.RemoteAddr().String()] = true
		c.Close()
	}
	if len(seen) != 2 {
		t.Errorf("asked only %v", seen)
	}
}
