package ha

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/bruhautomation/openigor/internal/lan"
)

// Peer, when it is set, gives an address to try for a name nobody answers to: Home Assistant's own, from
// the line it keeps to the device.
var Peer = func() string { return "" }

var found sync.Map // name → address

// Dial is a connection to a host, also to one whose name ends in .local: small systems have nothing
// that looks those up.
func Dial(ctx context.Context, network, addr string) (net.Conn, error) {
	d := net.Dialer{Timeout: 8 * time.Second, KeepAlive: 20 * time.Second}
	host, port, err := net.SplitHostPort(addr)
	if err != nil || lan.Finds || !strings.HasSuffix(strings.ToLower(host), ".local") {
		return d.DialContext(ctx, network, addr)
	}
	if ip, ok := found.Load(host); ok {
		if c, err := d.DialContext(ctx, network, net.JoinHostPort(ip.(string), port)); err == nil {
			return c, nil
		}
		found.Delete(host)
	}
	ip, err := ask(ctx, host)
	if err != nil {
		if ip = Peer(); ip == "" {
			return nil, err
		}
	}
	c, err := d.DialContext(ctx, network, net.JoinHostPort(ip, port))
	if err == nil {
		found.Store(host, ip)
	}
	return c, err
}

// ask asks the network who has a name.
func ask(ctx context.Context, name string) (string, error) {
	c, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return "", err
	}
	defer c.Close()
	q := []byte{0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0}
	for _, l := range strings.Split(strings.TrimSuffix(name, "."), ".") {
		if len(l) == 0 || len(l) > 63 {
			return "", errors.New("not a name: " + name)
		}
		q = append(append(q, byte(len(l))), l...)
	}
	q = append(q, 0, 0, 1, 0x80, 1) // an address, answered to us alone
	buf := make([]byte, 9000)
	for range 3 {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if _, err := c.WriteToUDP(q, &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}); err != nil {
			return "", err
		}
		_ = c.SetReadDeadline(time.Now().Add(900 * time.Millisecond))
		for {
			n, _, err := c.ReadFromUDP(buf)
			if err != nil {
				break
			}
			if ip := address(buf[:n], name); ip != "" {
				return ip, nil
			}
		}
	}
	return "", errors.New("nobody on the network is " + name)
}

// address finds a name's address in an answer.
func address(m []byte, name string) string {
	if len(m) < 12 {
		return ""
	}
	word := func(i int) int { return int(binary.BigEndian.Uint16(m[i:])) }
	read := func(i int) (string, int) {
		var out []string
		end := -1
		for hops := 0; i < len(m) && hops < 40; hops++ {
			n := int(m[i])
			switch {
			case n == 0:
				if end < 0 {
					end = i + 1
				}
				return strings.Join(out, "."), end
			case n&0xc0 == 0xc0:
				if i+1 >= len(m) {
					return "", -1
				}
				if end < 0 {
					end = i + 2
				}
				i = word(i) & 0x3fff
			default:
				if i+1+n > len(m) {
					return "", -1
				}
				out = append(out, string(m[i+1:i+1+n]))
				i += n + 1
			}
		}
		return "", -1
	}
	i := 12
	for range word(4) {
		if _, i = read(i); i < 0 {
			return ""
		}
		i += 4
	}
	for range word(6) + word(8) + word(10) {
		var n string
		if n, i = read(i); i < 0 || i+10 > len(m) {
			return ""
		}
		kind, size := word(i), word(i+8)
		i += 10
		if i+size > len(m) {
			return ""
		}
		if kind == 1 && size == 4 && strings.EqualFold(n, strings.TrimSuffix(name, ".")) {
			return net.IP(m[i : i+4]).String()
		}
		i += size
	}
	return ""
}
