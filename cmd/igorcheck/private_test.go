package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLeaks(t *testing.T) {
	bad := map[string]string{
		"mac.md":    "wlan0 is at 4c:11:ae:0b:22:9d",
		"addr.md":   "it answers at 192.168.1.40",
		"mail.md":   "ask someone@somewhere.net",
		"wifi.md":   `ssid="Our House"`,
		"key.md":    "token: abcdef0123456789abcdef",
		"serial.md": "serial: 1a2b3c4d5e",
		"home.md":   "copy it from /home/somebody/files",
		"nv-1.txt":  "nothing",
		"boot.img":  "nothing",
		"data":      "a\x00b",
	}
	dir := t.TempDir()
	for n, s := range bad {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	found, err := leaks(dir)
	if err != nil {
		t.Fatal(err)
	}
	for n, s := range bad {
		hit := false
		for _, f := range found {
			hit = hit || strings.HasPrefix(f, n)
			if len(s) > 12 && strings.Contains(f, s[len(s)-8:]) {
				t.Errorf("the finding repeats it: %s", f)
			}
		}
		if !hit {
			t.Errorf("%s passed: %q", n, s)
		}
	}
	good := t.TempDir()
	_ = os.WriteFile(filepath.Join(good, "a.md"), []byte("The sensor is at 0-0068 and the server at 192.0.2.7. Kernel 6.12.1.\nThe serial number goes in every command."), 0o644)
	if found, _ := leaks(good); len(found) > 0 {
		t.Error(found)
	}
}

// Everything that is shared passes the same check.
func TestOurOwn(t *testing.T) {
	for _, d := range []string{"../../devices", "../../chips", "../../skills", "../../docs"} {
		found, err := leaks(d)
		if err != nil {
			t.Error(err)
		}
		for _, f := range found {
			t.Error(filepath.Base(d) + "/" + f)
		}
	}
}
