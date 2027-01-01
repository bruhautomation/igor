package ha

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	esphome "github.com/ygelfand/go-esphome-device"
)

// With another identity Home Assistant would take it for another device, and the first one to set the
// key keeps it.
func TestIdentity(t *testing.T) {
	dir := t.TempDir()
	a, err := WhoAmI(dir, "Kitchen Panel!", func() string { return "02:00:5e:12:4f:2a" })
	if err != nil {
		t.Fatal(err)
	}
	if a.Paired() || a.MAC != "02:00:5E:12:4F:2A" || a.Node != "kitchen-panel-124f2a" || a.First != "Kitchen Panel! 4F2A" {
		t.Error(a.Node, a.MAC, a.First, a.Paired())
	}
	var one, two esphome.PSK
	one[0], two[0] = 1, 2
	if err := a.take(one); err != nil {
		t.Fatal(err)
	}
	b, err := WhoAmI(dir, "Another name", func() string { t.Error("it asked for an address it has"); return "" })
	if err != nil {
		t.Fatal(err)
	}
	if b.Node != a.Node || b.MAC != a.MAC || b.First != a.First || !b.Paired() || *b.key() != one {
		t.Error("it became somebody else")
	}
	if b.take(two) == nil || *b.key() != one {
		t.Error("a second Home Assistant took it over")
	}
	if err := b.forget(); err != nil || b.Paired() || b.take(two) != nil || *b.key() != two {
		t.Error("it cannot be added again", err)
	}
	if c, err := WhoAmI(dir, "x", nil); err != nil || c.Node != a.Node || c.MAC != a.MAC || *c.key() != two {
		t.Error("it is not the same device after being added again", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "identity.json"), []byte("{half"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := WhoAmI(dir, "x", nil); err == nil {
		t.Error("a damaged identity was replaced without a word")
	}
	// One from before devices were named after what they are keeps the name it had.
	if err := os.WriteFile(filepath.Join(dir, "identity.json"), []byte(`{"node":"igor-abcdef","mac":"02:00:5E:AB:CD:EF","key":""}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if d, err := WhoAmI(dir, "Echo Dot", nil); err != nil || d.Node != "igor-abcdef" || d.First != "" {
		t.Error("an old device got another name", d, err)
	}
	// Without an address of its own to go by, it still gets one, and two are not the same.
	if d, err := WhoAmI(t.TempDir(), "Echo Dot", func() string { return "" }); err != nil || d.MAC == "" || !strings.HasPrefix(d.First, "Echo Dot ") || len(d.First) != 13 {
		t.Error(d, err)
	}
}

// A sign-in is kept, renewed when it runs out, and not asked for again and again once it is refused.
func TestSignIn(t *testing.T) {
	var asked atomic.Int32
	var no atomic.Bool
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/token" {
			http.NotFound(w, r)
			return
		}
		asked.Add(1)
		if no.Load() || r.FormValue("grant_type") == "refresh_token" && r.FormValue("refresh_token") != "keep" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"short","refresh_token":"keep","expires_in":1800}`))
	}))
	defer s.Close()
	dir := t.TempDir()
	c := NewClient(dir)
	if _, _, err := c.bearer(); err == nil {
		t.Error("a token without a sign-in")
	}
	if err := c.SignIn(s.URL+"/", "http://192.0.2.7/", "code"); err != nil {
		t.Fatal(err)
	}
	if _, tok, err := c.bearer(); err != nil || tok != "short" || asked.Load() != 1 {
		t.Error(tok, err, asked.Load())
	}
	// After a restart only the lasting part is there.
	c = NewClient(dir)
	if _, tok, err := c.bearer(); err != nil || tok != "short" || c.Base() != s.URL {
		t.Error(tok, err, c.Base())
	}
	c = NewClient(dir)
	no.Store(true)
	if _, _, err := c.bearer(); !errors.Is(err, errRefused) {
		t.Error("refused, and it says", err)
	}
	asked.Store(0)
	ctx, stop := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer stop()
	c.Run(ctx)
	if n := asked.Load(); n != 1 {
		t.Errorf("asked %d times after a refusal: Home Assistant would ban it", n)
	}
	if err := c.SignIn(s.URL, "x", "bad"); err == nil {
		t.Error("a refused sign-in was taken")
	}
	if NewClient(dir).Base() != s.URL {
		t.Error("a failed sign-in threw the good one away")
	}
}

// A sign-in somebody made is worth more than what the app offers.
func TestGiven(t *testing.T) {
	c := NewClient(t.TempDir())
	c.acc = access{URL: "http://192.0.2.7:8123", Refresh: "r"}
	if err := c.Given("http://192.0.2.8:8098/line", "key"); err != nil || c.Through() || c.Base() != "http://192.0.2.7:8123" {
		t.Error("a sign-in was thrown away", err)
	}
	c.acc = access{}
	if err := c.Given("http://192.0.2.8:8098/line", "key"); err != nil || c.Full("/a") != "http://192.0.2.8:8098/line/key/a" {
		t.Error(c.Full("/a"), err)
	}
}

func TestFull(t *testing.T) {
	c := NewClient(t.TempDir())
	c.acc.URL = "http://192.0.2.7:8123"
	if c.Full("/a?b") != "http://192.0.2.7:8123/a?b" || c.Full("https://example.com/x") != "https://example.com/x" {
		t.Error(c.Full("/a?b"))
	}
}

// What comes from the network may be anything.
func FuzzAddress(f *testing.F) {
	f.Add([]byte("\x00\x00\x84\x00\x00\x00\x00\x01\x00\x00\x00\x00\x02ha\x05local\x00\x00\x01\x80\x01\x00\x00\x00\x78\x00\x04\xc0\x00\x02\x07"))
	f.Fuzz(func(_ *testing.T, b []byte) { address(b, "ha.local") })
}

func TestAddress(t *testing.T) {
	b := []byte("\x00\x00\x84\x00\x00\x00\x00\x01\x00\x00\x00\x00\x02ha\x05local\x00\x00\x01\x80\x01\x00\x00\x00\x78\x00\x04\xc0\x00\x02\x07")
	if a := address(b, "ha.local"); a != "192.0.2.7" {
		t.Error(a)
	}
	if a := address(b, "other.local"); a != "" {
		t.Error("somebody else's address was taken:", a)
	}
}
