//go:build linux

package setup

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/bruhautomation/igor/internal/hw"
)

// listen opens a port for what comes in at one interface only.
func listen(ctx context.Context, port, at string) (net.PacketConn, error) {
	c := net.ListenConfig{Control: func(_, _ string, r syscall.RawConn) (err error) {
		e := r.Control(func(fd uintptr) {
			err = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_REUSEADDR, 1)
			if err == nil {
				err = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_BROADCAST, 1)
			}
			if err == nil {
				err = unix.BindToDevice(int(fd), at)
			}
		})
		if err == nil {
			err = e
		}
		return err
	}}
	return c.ListenPacket(ctx, "udp4", port)
}

// Serve gives addresses to the phones and answers for every name with its own, until ctx is done.
func Serve(ctx context.Context, at string, ip netip.Addr) error {
	l := &leases{ip: ip, of: map[string]byte{}}
	to := func(from net.Addr) net.Addr { return from }
	// Whoever asks for an address has none yet, so the answer goes to everybody.
	all := func(net.Addr) net.Addr { return &net.UDPAddr{IP: net.IPv4bcast, Port: 68} }
	for port, a := range map[string]struct {
		answer func([]byte) []byte
		to     func(net.Addr) net.Addr
	}{":67": {l.answer, all}, ":53": {func(q []byte) []byte { return named(q, ip) }, to}} {
		c, err := listen(ctx, port, at)
		if err != nil {
			return err
		}
		go func() { <-ctx.Done(); c.Close() }()
		go func() {
			b := make([]byte, 2048)
			for ctx.Err() == nil {
				n, from, err := c.ReadFrom(b)
				if err != nil {
					time.Sleep(100 * time.Millisecond)
					continue
				}
				if r := a.answer(b[:n]); r != nil {
					_, _ = c.WriteTo(r, a.to(from))
				}
			}
		}()
	}
	return nil
}

// Wlan is the Wi-Fi of a device that base/init started: it keeps joining the networks it knows, and holds still
// while there is a file "open" in Dir.
type Wlan struct {
	Dir   string // setup's
	Card  string // wlan0
	Air   string // the name under which this radio opens a network of its own, when that is another
	AirOn string // what makes that name appear, where the driver has to be asked for it
	File  string // the known networks
	IP    netip.Addr
	Low   bool          // its 5 GHz band is not to be relied on
	Bound func(rw bool) // makes the settings partition ready to be written to, and read-only again

	mu   sync.Mutex
	near []Network
	last Choice
	stop func()
}

func run(name string, arg ...string) string {
	ctx, end := context.WithTimeout(context.Background(), 20*time.Second)
	defer end()
	b, err := exec.CommandContext(ctx, name, arg...).CombinedOutput()
	if err != nil {
		slog.Debug("setup", "ran", name, "args", arg, "err", err, "said", strings.TrimSpace(string(b)))
	}
	return string(b)
}

func (w *Wlan) path(name string) string { return filepath.Join(w.Dir, name) }

func (w *Wlan) Known() bool {
	b, _ := os.ReadFile(w.File)
	return blocks.Match(b)
}

func (w *Wlan) Scan() []Network {
	// Right after the start the radio is not there yet, and then for some seconds deaf.
	for range 60 {
		if _, err := net.InterfaceByName(w.Card); err == nil {
			break
		}
		time.Sleep(time.Second)
	}
	for i := range 8 {
		run("ifconfig", w.Card, "up")
		out := run("iw", "dev", w.Card, "scan")
		if n := seen(out); len(n) > 0 {
			w.near = n
			return n
		}
		said, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
		slog.Info("No network was seen", "try", i+1, "said", said, "bytes", len(out))
		time.Sleep(2 * time.Second)
	}
	return nil
}

func (w *Wlan) Address() string {
	if _, err := os.Stat(w.path("open")); err == nil {
		return ""
	}
	i, err := net.InterfaceByName(w.Card)
	if err != nil {
		return ""
	}
	all, _ := i.Addrs()
	for _, a := range all {
		if p, err := netip.ParsePrefix(a.String()); err == nil && p.Addr().Is4() && !p.Addr().IsLinkLocalUnicast() && p.Addr() != w.IP {
			return p.Addr().String()
		}
	}
	return ""
}

func (w *Wlan) air() string {
	if w.Air != "" {
		return w.Air
	}
	return w.Card
}

func (w *Wlan) Phones() int {
	return strings.Count(run("iw", "dev", w.air(), "station", "dump"), "Station ")
}

func (w *Wlan) Open(name string) error {
	if err := os.WriteFile(w.path("open"), nil, 0o644); err != nil {
		return err
	}
	run("killall", "wpa_supplicant")
	run("killall", "udhcpc")
	time.Sleep(time.Second)
	run("ifconfig", w.Card, "0.0.0.0")
	conf := w.path("own.conf")
	if err := os.WriteFile(conf, []byte(own(name, emptiest(w.near))), 0o600); err != nil {
		return err
	}
	at := w.air()
	w.wake(at)
	ctx, end := context.WithCancel(context.Background())
	run("ifconfig", at, "up")
	log, err := os.Create(w.path("own.log"))
	if err != nil {
		end()
		return err
	}
	c := exec.CommandContext(ctx, "wpa_supplicant", "-i", at, "-D", "nl80211", "-c", conf)
	c.Stdout, c.Stderr = log, log
	c.Cancel = func() error { return c.Process.Signal(syscall.SIGTERM) }
	c.WaitDelay = 3 * time.Second
	if err := c.Start(); err != nil {
		log.Close()
		end()
		return err
	}
	gone := make(chan struct{})
	go func() { _ = c.Wait(); log.Close(); close(gone) }()
	w.stop = func() { end(); <-gone; run("ifconfig", at, "0.0.0.0"); run("firewall") }
	for i := 0; ; i++ {
		select {
		case <-gone:
			return fmt.Errorf("wpa_supplicant ended, see %s", log.Name())
		case <-time.After(500 * time.Millisecond):
		}
		if strings.Contains(run("iw", "dev", at, "info"), "type AP") {
			break
		}
		if i > 20 {
			return fmt.Errorf("the radio does not open one, see %s", log.Name())
		}
	}
	run("ifconfig", at, w.IP.String(), "netmask", "255.255.255.0", "up")
	w.fence(at)
	return Serve(ctx, at, w.IP)
}

// wake has the driver make the interface for the device's own network. Once it is there, it stays.
func (w *Wlan) wake(at string) {
	if _, err := net.InterfaceByName(at); err == nil || w.AirOn == "" {
		return
	}
	run("sh", "-c", w.AirOn)
	for range 50 {
		if _, err := net.InterfaceByName(at); err == nil {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	slog.Warn("The radio did not make room for a network of its own", "name", at)
}

// fence lets the phones reach the page and nothing else of the device.
func (w *Wlan) fence(at string) {
	for _, t := range []string{"iptables", "ip6tables"} {
		rule := func(more ...string) {
			run("xtables-legacy-multi", append([]string{t, "-I", "INPUT", "-i", at}, more...)...)
		}
		rule("-j", "DROP") // each one goes before the last
		if t == "iptables" {
			rule("-p", "icmp", "-j", "ACCEPT")
			rule("-p", "tcp", "--dport", "80", "-j", "ACCEPT")
			rule("-p", "tcp", "--dport", "8080", "-j", "ACCEPT")
			rule("-p", "udp", "--dport", "53", "-j", "ACCEPT")
			rule("-p", "udp", "--dport", "67", "-j", "ACCEPT")
		}
	}
}

func (w *Wlan) Close() {
	if w.stop != nil {
		w.stop()
		w.stop = nil
	}
	_ = os.Remove("/run/wpa.log")
	_ = os.Remove(w.path("open"))
}

// Try has init look for one network only. What it knows is not touched until that one works.
func (w *Wlan) Try(c Choice) {
	w.last = c
	if err := os.WriteFile(w.path("try.conf"), []byte(w.as(head+c.block())), 0o600); err != nil {
		slog.Error("The network could not be tried", "err", err)
	}
}

func (w *Wlan) Drop() { _ = os.Remove(w.path("try.conf")) }

// as is a file of networks the way this radio wants it.
func (w *Wlan) as(file string) string {
	if w.Low {
		return low(file)
	}
	return file
}

// Steady has the networks that were saved without it, by the installer or an older version, be as the radio wants them.
func (w *Wlan) Steady() {
	b, err := os.ReadFile(w.File)
	if err != nil || w.as(string(b)) == string(b) {
		return
	}
	if err := w.save(w.as(string(b))); err != nil {
		slog.Warn("The networks stay as they were saved", "err", err)
		return
	}
	if w.Address() == "" { // base/init starts it again, and it reads the file
		run("killall", "wpa_supplicant")
	}
}

func (w *Wlan) Keep() error {
	was, _ := os.ReadFile(w.File)
	return w.save(prefer(w.as(with(string(was), w.last)), w.last.Name))
}

func (w *Wlan) save(text string) error {
	if w.Bound != nil {
		w.Bound(true)
		defer w.Bound(false)
	}
	if err := os.MkdirAll(filepath.Dir(w.File), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(w.File+".new", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	if e := f.Sync(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(w.File+".new", w.File)
}

func (w *Wlan) Why() string {
	b, _ := os.ReadFile("/run/wpa.log")
	return why(string(b), w.last.Name)
}

func (w *Wlan) Link() Link {
	l := linked(run("iw", "dev", w.Card, "link"))
	l.Address = w.Address()
	return l
}

// Again ends what base/init started, which starts it once more.
func (w *Wlan) Again() {
	_ = os.Remove("/run/wpa.log")
	run("killall", "wpa_supplicant")
	run("killall", "udhcpc")
	run("ifconfig", w.Card, "0.0.0.0") // the old address is no sign of being in the new network
}

func (w *Wlan) Nearer() string {
	return better(spots(run("iw", "dev", w.Card, "scan")), w.Link(), w.Low)
}

func (w *Wlan) Move(to string) bool {
	if !strings.Contains(run("wpa_cli", "-p", "/run/wpa_supplicant", "-i", w.Card, "roam", to), "OK") {
		return false
	}
	for range 20 {
		time.Sleep(500 * time.Millisecond)
		if w.Link().at == to {
			return true
		}
	}
	return false
}

// Answers asks the router, and believes that it is away only when not even its hardware address is known any more: some
// do not answer to this.
func (w *Wlan) Answers() bool {
	b, _ := os.ReadFile("/proc/net/route")
	to := gateway(string(b), w.Card)
	if to == "" {
		return true
	}
	said := run("ping", "-c", "3", "-W", "2", to)
	if !strings.Contains(said, "transmitted") || strings.Contains(said, "bytes from") {
		return true
	}
	b, _ = os.ReadFile("/proc/net/arp")
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Fields(l); len(f) > 2 && f[0] == to {
			return f[2] != "0x0"
		}
	}
	return false
}

// Refused is whether the password was the reason.
func (w *Wlan) Refused() bool {
	b, _ := os.ReadFile("/run/wpa.log")
	return refused(string(b))
}

const lock = "/run/data.lock"

// Data makes /data ready to be written to, as base/keep does, and read-only again.
func Data(rw bool) {
	if !rw {
		unix.Sync()
		_ = unix.Mount("", "/data", "", unix.MS_REMOUNT|unix.MS_RDONLY|unix.MS_NOATIME, "")
		_ = os.Remove(lock)
		return
	}
	for i := 0; os.Mkdir(lock, 0o755) != nil && i < 60; i++ {
		time.Sleep(time.Second)
	}
	if err := unix.Mount("", "/data", "", unix.MS_REMOUNT|unix.MS_NOATIME, ""); err != nil {
		slog.Error("The settings cannot be written to", "err", err)
	}
}

// Kept is what makes a device somebody's. The maker's files for the radio and the sound stay, and so does the
// system: without them it would not start.
var Kept = []string{"igor", "igor-app", "wifi/wpa.conf", "wifi/wpa.conf.new"}

// Erase takes everything away that was set or saved since the device was made one of Igor's, and starts it again.
func (s *Setup) Erase(data string, again func()) {
	s.Is(func(is *State) { is.Erasing, is.Reset = true, 0 })
	time.Sleep(2 * s.Times.Step) // it is shown
	Data(true)                   // and stays that way: nothing may be saved once more
	for _, k := range Kept {
		if err := os.RemoveAll(filepath.Join(data, k)); err != nil {
			slog.Error("Not everything could be erased", "what", k, "err", err)
		}
	}
	unix.Sync()
	slog.Info("Everything was erased")
	again()
}

// Restart starts the device again.
func Restart() {
	run("reboot")
	time.Sleep(20 * time.Second)
	run("reboot", "-f")
}

// Settle waits while something new is on trial, for half a minute longer than a trial takes that goes well. A start in
// the middle of one counts as one that failed, and the device would go back to the version before.
func (s *Setup) Settle(trial func() bool, most time.Duration) {
	for till := time.Now().Add(most); trial() && time.Now().Before(till); time.Sleep(s.Times.Step) {
		s.Is(func(is *State) { is.Waits = true })
	}
}

// Leave starts the device again, or switches it off. save keeps what was set a moment ago. Nothing is written to the
// flash by then, and the first process of most devices does not listen to the polite way: so it does not wait long.
func Leave(off bool, save func()) {
	what := "reboot"
	if off {
		what = "poweroff"
	}
	slog.Info("Somebody asked for it", "what", what)
	save()
	unix.Sync()
	run(what)
	time.Sleep(3 * time.Second)
	run(what, "-f")
}

// Doors has the page answer at a socket in Dir, for the program to hand on what comes to its own.
func (s *Setup) Doors(ctx context.Context, user int) error {
	p := filepath.Join(s.Dir, "page")
	_ = os.Remove(p)
	l, err := net.Listen("unix", p)
	if err != nil {
		return err
	}
	if err := os.Chown(p, user, user); err != nil {
		slog.Warn("The page belongs to nobody", "err", err)
	}
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() { <-ctx.Done(); _ = srv.Close() }()
	go func() { _ = srv.Serve(l) }()
	p = filepath.Join(s.Dir, "own")
	_ = os.Remove(p)
	o, err := net.Listen("unix", p)
	if err != nil {
		return err
	}
	if err := os.Chown(p, user, user); err != nil {
		slog.Warn("What the settings ask for belongs to nobody", "err", err)
	}
	_ = os.Chmod(p, 0o600)
	own := &http.Server{Handler: s.Own(ctx), ReadHeaderTimeout: 10 * time.Second}
	go func() { <-ctx.Done(); _ = own.Close() }()
	go func() { _ = own.Serve(o) }()
	return nil
}

// Watch erases everything when the buttons are held long enough, and does what the program asks for with a file.
// Each of it is the last thing that happens.
func (s *Setup) Watch(ctx context.Context, keys <-chan hw.Key, h Hold, ask string, do func(what string)) {
	t := time.NewTicker(200 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case k := <-keys:
			h.Key(k.Name, k.Down, time.Now())
		case <-t.C:
		}
		left, now := h.Left(time.Now())
		s.Is(func(is *State) { is.Reset = left })
		if b, err := os.ReadFile(ask); err == nil {
			_ = os.Remove(ask)
			switch w := strings.TrimSpace(string(b)); w {
			case AskErase:
				now = true
			case AskRestart, AskOff:
				do(w)
				return
			}
		}
		if now {
			do(AskErase)
			return
		}
	}
}
