package ha

import (
	"net"
	"reflect"
	"testing"
)

func TestReachable(t *testing.T) {
	at := func(s string) []net.Addr { ip, n, _ := net.ParseCIDR(s); n.IP = ip; return []net.Addr{n} }
	have := map[string][]net.Addr{"lo": at("127.0.0.1/8"), "usb0": at("172.16.42.1/24"), "wlan0": at("192.168.1.20/24"), "eth0": at("10.1.0.5/24")}
	head := "Iface\tDestination\tGateway\tFlags\n"
	for _, c := range []struct {
		what, routes string
		want         []string
	}{
		{"the way out", head + "usb0\t002A10AC\t00000000\t0001\nwlan0\t00000000\t0101A8C0\t0003\n", []string{"192.168.1.20"}},
		{"no way out", head + "usb0\t002A10AC\t00000000\t0001\n", []string{"10.1.0.5", "192.168.1.20"}},
		{"nothing known", "", []string{"10.1.0.5", "192.168.1.20"}},
		{"a way that is gone", head + "ppp0\t00000000\t0101A8C0\t0003\n", []string{"10.1.0.5", "192.168.1.20"}},
	} {
		if got := reachable(have, c.routes); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.what, got, c.want)
		}
	}
}
