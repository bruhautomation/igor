package setup

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// air is a Wi-Fi that is not there.
type air struct {
	mu            sync.Mutex
	known, reach  bool   // it knows a network, and that one is there
	right         string // the password that works
	open, broken  bool
	opens, phones int
	anew          int
	tried         *Choice
	kept          []string
}

func (a *air) in(f func()) { a.mu.Lock(); defer a.mu.Unlock(); f() }
func (a *air) Scan() []Network {
	return []Network{{Name: "Home", Signal: -50, Lock: true}, {Name: "New", Signal: -60, Lock: true, SAE: true}}
}
func (a *air) Open(string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.opens++; a.broken {
		return errors.New("no")
	}
	a.open = true
	return nil
}
func (a *air) Close() { a.in(func() { a.open = false }) }
func (a *air) Address() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.open && (a.tried != nil && a.tried.Password == a.right || a.tried == nil && a.known && a.reach) {
		return "192.0.2.9"
	}
	return ""
}
func (a *air) Phones() int  { a.mu.Lock(); defer a.mu.Unlock(); return a.phones }
func (a *air) Known() bool  { return a.known }
func (a *air) Try(c Choice) { a.in(func() { a.tried = &c }) }
func (a *air) Drop()        { a.in(func() { a.tried = nil }) }
func (a *air) Keep() error  { a.in(func() { a.kept = append(a.kept, a.tried.Name) }); return nil }
func (a *air) Why() string  { return "The password was not right." }
func (a *air) Refused() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.tried != nil && a.tried.Password != a.right
}

func begin(t *testing.T, a *air) (*Setup, chan struct{}, context.CancelFunc) {
	s := &Setup{Dir: t.TempDir(), Page: "http://192.168.4.1", Radio: a, Name: func() string { return "Echo Dot 4F2A" },
		Times: Times{First: 60 * time.Millisecond, Join: 60 * time.Millisecond, Again: 80 * time.Millisecond, Look: 60 * time.Millisecond, Step: time.Millisecond}}
	if err := s.Begin(); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	return s, done, stop
}

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 2000 {
		if ok() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("never: " + what)
}

func (s *Setup) told(p string) func() bool {
	return func() bool { is, ok := Read(s.Dir); return ok && is.Phase == p }
}

// A device in a network it knows opens nothing, now or later.
func TestKnown(t *testing.T) {
	a := &air{known: true, reach: true}
	s, done, stop := begin(t, a)
	defer stop()
	<-done
	if is, ok := Read(s.Dir); !ok || is != (State{Power: true, Wifi: true}) || a.opens != 0 {
		t.Error(is, ok, a.opens)
	}
}

// A new one opens its own, a wrong password brings that back with the reason, and the right one is kept.
func TestJoin(t *testing.T) {
	a := &air{right: "long enough"}
	s, done, stop := begin(t, a)
	defer stop()
	until(t, "open", s.told(Open))
	if is, _ := Read(s.Dir); is.Network != "Echo Dot 4F2A" || is.Known || is.Page != s.Page {
		t.Error(is)
	}
	srv := s.Handler()
	ask := func(host, method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
		r.Header.Set("X-Igor", "1")
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, r)
		return w
	}
	for _, p := range [][2]string{{"captive.apple.com", "/hotspot-detect.html"}, {"connectivitycheck.gstatic.com", "/generate_204"}, {"192.168.4.1", "/anything"}} {
		if w := ask(p[0], "GET", p[1], ""); w.Code != http.StatusFound || w.Header().Get("Location") != "http://192.168.4.1/" {
			t.Error(p, w.Code, w.Header())
		}
	}
	if w := ask("192.168.4.1", "GET", "/", ""); w.Code != 200 || !strings.Contains(w.Body.String(), "Choose your Wi-Fi") {
		t.Error(w.Code)
	}
	var st struct{ Near []Network }
	if err := json.Unmarshal(ask("192.168.4.1", "GET", "/setup/state", "").Body.Bytes(), &st); err != nil || len(st.Near) != 2 || st.Near[0].Name != "Home" {
		t.Error(st, err)
	}
	if w := ask("192.168.4.1", "POST", "/setup/join", `{"Name":"New","Password":"short"}`); w.Code != http.StatusBadRequest {
		t.Error("a password that cannot be one was taken", w.Code)
	}
	if w := ask("elsewhere.example", "POST", "/setup/join", `{"Name":"New","Password":"long enough"}`); w.Code != http.StatusFound {
		t.Error("another site could choose", w.Code)
	}
	if w := ask("192.168.4.1", "POST", "/setup/join", `{"Name":"New","Password":"wrong wrong"}`); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	until(t, "the reason", func() bool {
		is, _ := Read(s.Dir)
		return is.Phase == Open && is.Trouble == "The password was not right."
	})
	if len(a.kept) != 0 {
		t.Error("a network that does not work was kept")
	}
	if w := ask("192.168.4.1", "POST", "/setup/join", `{"Name":"New","Password":"long enough"}`); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	<-done
	if is, _ := Read(s.Dir); is != (State{Power: true, Wifi: true}) || len(a.kept) != 1 || a.kept[0] != "New" || !a.tried.SAE {
		t.Error(is, a.kept, a.tried)
	}
}

// Somebody at the screen has it look once more, and is not interrupted by the networks it knows.
func TestLook(t *testing.T) {
	a := &air{known: true}
	s, done, stop := begin(t, a)
	defer func() { stop(); <-done }()
	until(t, "open", s.told(Open))
	opens := func() (n int) { a.in(func() { n = a.opens }); return }
	ask := func(method, path string) int {
		r := httptest.NewRequest(method, s.Page+path, nil)
		r.Header.Set("X-Igor", "1")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		return w.Code
	}
	was := opens()
	for end := time.Now().Add(4 * s.Times.Again); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		ask("GET", "/setup/state")
	}
	if opens() != was {
		t.Error("it went looking while somebody was choosing")
	}
	if is, _ := Read(s.Dir); !is.Looks {
		t.Error("it does not say that it can look again")
	}
	if c := ask("POST", "/setup/look"); c != 200 {
		t.Error(c)
	}
	until(t, "another look", func() bool { return opens() > was && s.told(Open)() })
}

// A router that comes back after a power cut is found without anybody, but not while somebody is choosing.
func TestRouterComesBack(t *testing.T) {
	a := &air{known: true, phones: 1}
	s, done, stop := begin(t, a)
	defer stop()
	until(t, "open", s.told(Open))
	a.in(func() { a.reach = true })
	time.Sleep(200 * time.Millisecond)
	if !s.told(Open)() {
		t.Error("it left somebody who was choosing")
	}
	a.in(func() { a.phones = 0 })
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("it did not go back")
	}
	if len(a.kept) != 0 {
		t.Error(a.kept)
	}
}

// A radio that cannot open a network keeps the device looking for the known one.
func TestNoOwnNetwork(t *testing.T) {
	a := &air{known: true, broken: true}
	_, done, stop := begin(t, a)
	defer stop()
	until(t, "a second try", func() bool { a.mu.Lock(); defer a.mu.Unlock(); return a.opens > 1 })
	a.in(func() { a.reach = true })
	<-done
}

func TestFile(t *testing.T) {
	old := "ctrl_interface=/run/wpa_supplicant\nnetwork={\n ssid=486f6d65\n scan_ssid=1\n psk=aa\n}\nnetwork={\n\tssid=\"Cabin\"\n\tpsk=\"what ever\"\n}\n"
	n := with(old, Choice{Name: "Home", Password: "new password"})
	if strings.Count(n, "network={") != 2 || strings.Contains(n, "psk=aa") || !strings.Contains(n, `"Cabin"`) || strings.Contains(n, "new password") || !strings.HasPrefix(n, head) {
		t.Error(n)
	}
	if n = with(n, Choice{Name: "Cabin"}); strings.Count(n, "network={") != 2 || strings.Contains(n, `"Cabin"`) || !strings.Contains(n, "key_mgmt=NONE") {
		t.Error(n)
	}
	if n = with("", Choice{Name: "A"}); !strings.HasPrefix(n, head) || strings.Count(n, "network={") != 1 {
		t.Error(n)
	}
	// The example of IEEE 802.11i, H.4.
	if b := (Choice{Name: "IEEE", Password: "password"}).block(); !strings.Contains(b, "psk=f42c6fc52df0ebef9ebb4b90b38a5f902e83fe1b135a70e23aed762e9710a12e") {
		t.Error(b)
	}
	for _, c := range []Choice{{}, {Name: strings.Repeat("x", 33)}, {Name: "a", Password: "1234567"}, {Name: "a", Password: "12345678\n}"}} {
		if c.Good() == nil {
			t.Errorf("%+v passed", c)
		}
	}
}

// The lower band comes first, once, and a network chosen again does not stay there twice.
func TestLow(t *testing.T) {
	is := low(with("", Choice{Name: "Home", Password: "first password"}))
	if strings.Count(is, "network={") != 2 || strings.Count(is, "priority=1") != 1 || strings.Count(is, "freq_list=2412 ") != 1 || strings.Count(is, "psk=") != 2 || !blocks.MatchString(is) {
		t.Error(is)
	}
	if strings.Index(is, "freq_list") > strings.LastIndex(is, "network={") {
		t.Error("the lower band is not the first:", is)
	}
	if low(is) != is {
		t.Error("it grows:", low(is))
	}
	old := "ctrl_interface=/run/wpa_supplicant\nnetwork={\n\tssid=\"Cabin\"\n\tpsk=\"what } ever\"\n}\n"
	if n := low(old); strings.Count(n, "what } ever") != 2 || strings.Count(n, "network={") != 2 || !strings.HasPrefix(n, head) {
		t.Error(n)
	}
	n := low(with(is, Choice{Name: "Home", Password: "second password"}))
	if strings.Count(n, "network={") != 2 || n == is {
		t.Error(n)
	}
}

func TestSeen(t *testing.T) {
	all := seen("BSS 02:00:5e:00:00:01(on wlan0)\n\tfreq: 2412.0\n\tcapability: ESS Privacy (0x0411)\n\tsignal: -70.00 dBm\n\tSSID: Home\n\tRSN:\t * Version: 1\n\t\t * Authentication suites: PSK\n" +
		"BSS 02:00:5e:00:00:02(on wlan0) -- associated\n\tfreq: 5745\n\tsignal: -48.00 dBm\n\tSSID: Home\n\t\t * Authentication suites: PSK SAE\n" +
		"BSS 02:00:5e:00:00:03(on wlan0)\n\tfreq: 2437\n\tsignal: -60.00 dBm\n\tSSID: Caf\\xc3\\xa9\n" +
		"BSS 02:00:5e:00:00:04(on wlan0)\n\tfreq: 2437\n\tsignal: -61.00 dBm\n\tSSID: \\x00\\x00\\x00\n" +
		"BSS 02:00:5e:00:00:05(on wlan0)\n\tfreq: 2437\n\tsignal: -40.00 dBm\n\tSSID: Office\n\t\t * Authentication suites: IEEE 802.1X\n" +
		"BSS 02:00:5e:00:00:06(on wlan0)\n\tfreq: 2462\n\tsignal: -80.00 dBm\n\tSSID: Newest\n\t\t * Authentication suites: SAE\n")
	if len(all) != 3 || all[0].Name != "Home" || all[0].Signal != -48 || !all[0].Lock || all[0].SAE || all[1].Name != "Café" || all[1].Lock || all[2].Name != "Newest" || !all[2].SAE {
		t.Errorf("%+v", all)
	}
	if f := emptiest([]Network{{mhz: 2412, Signal: -40}, {mhz: 2437, Signal: -50}, {mhz: 5200, Signal: -20}}); f != 2462 {
		t.Error(f)
	}
}

// A phone asks for an address, says yes to it, and asks for another one's.
func TestAddresses(t *testing.T) {
	l := &leases{ip: netip.MustParseAddr("192.168.4.1"), of: map[string]byte{}}
	ask := func(mac, kind byte, more ...byte) []byte {
		q := make([]byte, 240)
		q[0], q[1], q[2] = 1, 1, 6
		q[4], q[7], q[33] = 9, 7, mac
		binary.BigEndian.PutUint32(q[236:], 0x63825363)
		return l.answer(append(append(append(q, 53, 1, kind), more...), 255))
	}
	o := ask(1, 1)
	if len(o) < 300 || o[0] != 2 || o[4] != 9 || o[242] != 2 || o[16] != 192 || o[19] != 10 || o[33] != 1 {
		t.Fatal(o)
	}
	if r := ask(1, 3, 50, 4, 192, 168, 4, 10, 54, 4, 192, 168, 4, 1); r[242] != 5 || r[19] != 10 {
		t.Error("its own was refused", r[242], r[19])
	}
	if r := ask(2, 3, 50, 4, 192, 168, 4, 10); r[242] != 6 {
		t.Error("another one's was given away")
	}
	if r := ask(2, 3, 50, 4, 10, 0, 0, 1, 54, 4, 10, 0, 0, 2); r != nil {
		t.Error("it answered for another server")
	}
	if ask(1, 1)[19] != 10 || ask(2, 1)[19] == 10 {
		t.Error("two got the same one")
	}
	for i := range 250 {
		ask(byte(i), 1)
	}
	if len(l.of) > places {
		t.Error(len(l.of))
	}
	for _, q := range [][]byte{nil, make([]byte, 50), make([]byte, 300), append(make([]byte, 240), 53, 200)} {
		if l.answer(q) != nil {
			t.Error("nonsense was answered")
		}
	}
}

func TestNames(t *testing.T) {
	ip := netip.MustParseAddr("192.168.4.1")
	q := append([]byte{1, 2, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0, 5}, "apple\x03com\x00\x00\x01\x00\x01"...)
	r := named(q, ip)
	if r[0] != 1 || r[1] != 2 || r[2] != 0x85 || r[7] != 1 || string(r[len(r)-4:]) != string([]byte{192, 168, 4, 1}) {
		t.Error(r)
	}
	q[len(q)-3] = 28 // for IPv6 there is none
	if r = named(q, ip); r == nil || r[7] != 0 || len(r) != len(q) {
		t.Error(r)
	}
	for _, q := range [][]byte{nil, make([]byte, 30), append([]byte{1, 2, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0}, 40, 1, 2, 3, 4, 5)} {
		if named(q, ip) != nil {
			t.Error("nonsense was answered")
		}
	}
}

// Everything is erased only by holding both, without a break, for long.
func TestHold(t *testing.T) {
	at := time.Unix(1000, 0)
	h := HoldOf([]string{"action", "volume-up", "volume-down"})
	h.Key("volume-up", true, at)
	if n, now := h.Left(at.Add(time.Minute)); n != 0 || now {
		t.Error("one button was enough")
	}
	h.Key("volume-down", true, at)
	if n, _ := h.Left(at.Add(time.Second)); n != 0 {
		t.Error("it spoke at once")
	}
	if n, now := h.Left(at.Add(3 * time.Second)); n != 9 || now {
		t.Error(n, now)
	}
	h.Key("volume-up", false, at.Add(11*time.Second))
	if n, now := h.Left(at.Add(13 * time.Second)); n != 0 || now {
		t.Error("it was let go", n, now)
	}
	h.Key("volume-up", true, at.Add(14*time.Second))
	if _, now := h.Left(at.Add(25 * time.Second)); now {
		t.Error("the time before counted")
	}
	if _, now := h.Left(at.Add(26 * time.Second)); !now {
		t.Error("it was held long enough")
	}
	if _, now := h.Left(at.Add(27 * time.Second)); now {
		t.Error("twice")
	}
	one := HoldOf([]string{"action"})
	one.Key("action", true, at)
	if _, now := one.Left(at.Add(20 * time.Second)); now {
		t.Error("a single button needs longer")
	}
	if _, now := one.Left(at.Add(25 * time.Second)); !now {
		t.Error("that was long enough")
	}
	none := HoldOf(nil)
	none.Key("power", true, at)
	if _, now := none.Left(at.Add(time.Hour)); now {
		t.Error("a device without such buttons was erased")
	}
}

// What the files of a state look like while they are written is never seen.
func TestState(t *testing.T) {
	d := t.TempDir()
	if _, ok := Read(d); ok {
		t.Error("nobody is there")
	}
	_ = os.WriteFile(filepath.Join(d, "state.json"), []byte("{half"), 0o644)
	if _, ok := Read(d); ok {
		t.Error("half a file passed")
	}
}
