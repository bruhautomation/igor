package main

import (
	"bytes"
	"io"
	"net/http/httptest"
	"testing"

	"github.com/bruhautomation/igor/internal/settings"
)

func TestHostOf(t *testing.T) {
	for in, is := range map[string]string{"": "", " 192.0.2.5 ": "192.0.2.5", "192.0.2.5:8123": "192.0.2.5", "http://homeassistant.local:8123/lovelace": "homeassistant.local", "https://ha.example": "ha.example",
		"[2001:db8::1]:8123": "2001:db8::1", "2001:db8::1": "2001:db8::1", "my house": "!", "http://": "!", "a,b": "!"} {
		got, err := hostOf(in)
		if (err != nil) != (is == "!") || err == nil && got != is {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
}

// The address somebody gives along with the network is kept, and the setup still gets all that was sent.
func TestHomeward(t *testing.T) {
	set, err := settings.Open(t.TempDir(), func(string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	g := &igor{set: set}
	for _, c := range [][2]string{{`{"Name":"x","Password":"12345678","Home":""}`, ""}, {`{"Name":"x","Home":"http://192.0.2.5:8123/"}`, "192.0.2.5"}, {`{"Name":"x","Home":"no such thing"}`, "192.0.2.5"}, {`nothing`, "192.0.2.5"}} {
		r := httptest.NewRequest("POST", "/setup/join", bytes.NewReader([]byte(c[0])))
		g.homeward(r)
		if b, _ := io.ReadAll(r.Body); string(b) != c[0] || r.ContentLength != int64(len(c[0])) {
			t.Errorf("the setup got %q", b)
		}
		if set.Str(homeKey) != c[1] {
			t.Errorf("%s: %q", c[0], set.Str(homeKey))
		}
	}
}
