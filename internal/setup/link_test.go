package setup

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func (a *air) Link() Link       { return Link{Name: "Home", Signal: -50, Address: a.Address(), at: "a"} }
func (a *air) Again()           { a.in(func() { a.anew++ }) }
func (a *air) Nearer() string   { return "" }
func (a *air) Move(string) bool { return false }
func (a *air) Answers() bool    { return true }

func (s *Setup) asks(method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.Own(context.Background()).ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	return w
}

func (s *Setup) told2(t *testing.T) (is Wifi) {
	t.Helper()
	if err := json.Unmarshal(s.asks("GET", "/api/wifi", "").Body.Bytes(), &is); err != nil {
		t.Error(err)
	}
	return is
}

// In a network, another one is tried: it is kept when it works, and otherwise the device goes back and says why.
func TestChange(t *testing.T) {
	a := &air{known: true, reach: true, right: "long enough"}
	s, done, stop := begin(t, a)
	defer stop()
	<-done
	idle := func() bool { return s.told2(t).Phase == Off }
	if w := s.asks("POST", "/api/wifi/look", ""); w.Code != 200 {
		t.Fatal(w.Code)
	}
	until(t, "the networks", func() bool { return idle() && len(s.told2(t).Near) == 2 })
	if w := s.asks("POST", "/api/wifi/join", `{"Name":"New","Password":"short"}`); w.Code != 400 {
		t.Error("a password that cannot be one was taken", w.Code)
	}
	if w := s.asks("POST", "/api/wifi/join", `{"Name":"New","Password":"wrong wrong"}`); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	if is := s.told2(t); is.Phase != Joining || is.To != "New" {
		t.Error(is)
	}
	if w := s.asks("POST", "/api/wifi/again", ""); w.Code != 409 {
		t.Error("two things at once", w.Code)
	}
	until(t, "the way back", idle)
	if is := s.told2(t); is.Trouble != "The password was not right." || is.Address == "" || len(a.kept) != 0 || a.anew != 2 {
		t.Error(is, a.kept, a.anew)
	}
	if w := s.asks("POST", "/api/wifi/join", `{"Name":"New","Password":"long enough"}`); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	until(t, "the new one", idle)
	if is := s.told2(t); is.Trouble != "" || len(a.kept) != 1 || a.kept[0] != "New" || a.tried != nil {
		t.Error(is, a.kept, a.tried)
	}
	if w := s.asks("POST", "/api/wifi/again", ""); w.Code != 200 {
		t.Error(w.Code)
	}
	until(t, "a start over", func() bool { return idle() && a.anew == 4 })
	if is, _ := Read(s.Dir); is.Phase != Off {
		t.Error("the first page shows it too", is)
	}
}

// While its own network is there, the settings leave the radio alone; and the page for phones has none of this.
func TestOwnFirst(t *testing.T) {
	a := &air{}
	s, done, stop := begin(t, a)
	defer func() { stop(); <-done }()
	until(t, "open", s.told(Open))
	for _, p := range []string{"look", "again"} {
		if w := s.asks("POST", "/api/wifi/"+p, ""); w.Code != 409 {
			t.Error(p, w.Code)
		}
	}
	r := httptest.NewRequest("POST", "http://192.168.4.1/api/wifi/again", nil)
	r.Header.Set("X-Igor", "1")
	w := httptest.NewRecorder()
	if s.Handler().ServeHTTP(w, r); w.Code == 200 || a.anew != 0 {
		t.Error("a phone can have it start over", w.Code)
	}
}

// walk is a radio whose place is played.
type walk struct {
	air
	is      Link
	to      string
	answers bool
	looks   int
	moves   []string
}

func (w *walk) Link() Link     { return w.is }
func (w *walk) Nearer() string { w.looks++; return w.to }
func (w *walk) Move(to string) bool {
	w.moves = append(w.moves, to)
	w.is.at, w.is.Signal = to, -30
	return true
}
func (w *walk) Answers() bool { return w.answers }

func TestMind(t *testing.T) {
	w := &walk{is: Link{Name: "Home", Signal: -65, Address: "192.0.2.9", at: "far"}, answers: true}
	var m minding
	now := time.Unix(1e6, 0)
	pass := func(d time.Duration) {
		for end := now.Add(d); now.Before(end); now = now.Add(10 * time.Second) {
			m.look(w, now, time.Second)
		}
	}
	pass(20 * time.Second)
	if w.looks != 0 {
		t.Error("it looked at once")
	}
	pass(4 * time.Hour)
	if w.looks < 5 || w.looks > 12 || len(w.moves) != 0 {
		t.Error("with nothing better it looks less and less often:", w.looks)
	}
	w.to = "near"
	pass(2 * time.Hour)
	if len(w.moves) != 1 || w.moves[0] != "near" {
		t.Error(w.moves)
	}
	was := w.looks
	if pass(2 * time.Hour); w.looks != was {
		t.Error("a strong one is good enough")
	}
	// A router that is gone for a minute changes nothing, and one that stays away not more than every quarter of an hour.
	w.answers = false
	pass(100 * time.Second)
	w.answers = true
	pass(5 * time.Minute)
	if w.anew != 0 {
		t.Error("it started over for a moment of silence")
	}
	w.answers = false
	pass(time.Hour)
	if w.anew < 2 || w.anew > 5 {
		t.Error(w.anew)
	}
	w.is = Link{}
	was = w.anew
	if pass(time.Hour); w.anew != was {
		t.Error("without a network base/init does it")
	}
}

const heard = "BSS 02:00:5E:00:00:01(on wlan0) -- associated\n\tfreq: 2437.0\n\tsignal: -65.00 dBm\n\tSSID: Home\n" +
	"BSS 02:00:5e:00:00:02(on wlan0)\n\tfreq: 2462.0\n\tsignal: -26.00 dBm\n\tSSID: Home\n" +
	"BSS 02:00:5e:00:00:03(on wlan0)\n\tfreq: 5805.0\n\tsignal: -14.00 dBm\n\tSSID: Home\n" +
	"BSS 02:00:5e:00:00:04(on wlan0)\n\tfreq: 2412.0\n\tsignal: -10.00 dBm\n\tSSID: Other\n" +
	"BSS 02:00:5e:00:00:05(on wlan0)\n\tfreq: 2412.0\n\tsignal: -58.00 dBm\n\tSSID: Home\n"

func TestBetter(t *testing.T) {
	all := spots(heard)
	now := linked("Connected to 02:00:5e:00:00:01 (on wlan0)\n\tSSID: Home\n\tfreq: 2437.0\n\tRX: 1 bytes (2 packets)\n\tsignal: -64 dBm\n")
	if len(all) != 5 || now.Name != "Home" || now.MHz != 2437 || now.Signal != -64 {
		t.Fatal(all, now)
	}
	if b := better(all, now, true); b != "02:00:5e:00:00:02" {
		t.Error("on the lower band:", b)
	}
	if b := better(all, now, false); b != "02:00:5e:00:00:03" {
		t.Error("on both:", b)
	}
	if b := better(append(all[:1:1], all[4]), now, true); b != "" {
		t.Error("a little better is not worth it:", b)
	}
	if b := better(all, Link{}, true); b != "" {
		t.Error("without a network:", b)
	}
	if l := linked("Not connected.\n"); l != (Link{}) {
		t.Error(l)
	}
}

// The network that was chosen last comes first, whichever was before.
func TestPrefer(t *testing.T) {
	a, b := Choice{Name: "A", Password: "first password"}, Choice{Name: "B", Password: "second password"}
	f := prefer(low(with(low(with("", a)), b)), "B")
	if strings.Count(f, "network={") != 4 || strings.Count(f, "priority=3\n") != 1 || strings.Count(f, "priority=2\n") != 1 || strings.Count(f, "priority=1\n") != 1 || !strings.HasPrefix(f, head) {
		t.Error(f)
	}
	g := prefer(low(with(f, a)), "A")
	if strings.Count(g, "network={") != 4 || strings.Count(g, "priority=3\n") != 1 || strings.Count(g, "psk=") != 4 || low(g) != g || prefer(g, "A") != g {
		t.Error(g)
	}
	for _, bl := range blocks.FindAllString(g, -1) {
		if a.in(bl) != (strings.Contains(bl, "priority=3") || strings.Contains(bl, "priority=2")) {
			t.Error(bl)
		}
	}
	if h := prefer("network={\n\tssid=\"Cabin\"\n\tpsk=\"what } ever\"\n}\n", "Cabin"); !strings.Contains(h, "what } ever") || !strings.Contains(h, "priority=2\n}") {
		t.Error(h)
	}
}

func TestGateway(t *testing.T) {
	table := "Iface\tDestination\tGateway\tFlags\nusb0\t00000000\t010010AC\t3\nwlan0\t000200C0\t00000000\t1\nwlan0\t00000000\t010200C0\t3\n"
	if g := gateway(table, "wlan0"); g != "192.0.2.1" {
		t.Error(g)
	}
	if g := gateway("", "wlan0"); g != "" {
		t.Error(g)
	}
}
