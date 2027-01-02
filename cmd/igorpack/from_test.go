package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestUnpack(t *testing.T) {
	sum := func(b string) string { s := sha256.Sum256([]byte(b)); return hex.EncodeToString(s[:]) }
	var z bytes.Buffer
	g := gzip.NewWriter(&z)
	_, _ = g.Write([]byte("a system"))
	g.Close()
	whole := map[string]string{"system.img.gz": z.String(), "system.img.sum": sum("a system") + "  -\n", "initrd": "start", "kernel": "k", "os": "1.0.920\n", "device.env": "A=b\nDEVICE=some-dot\n", "busybox": "not wanted"}
	make := func(change func(f map[string]string) (sums bool)) string {
		f := map[string]string{}
		for n, b := range whole {
			f[n] = b
		}
		first := ""
		for n, b := range f {
			first += fmt.Sprintf("%s  %s\n", sum(b), n)
		}
		if f["sums"] = first; change != nil && change(f) {
			f["sums"] = ""
			for n, b := range f {
				if n != "sums" {
					f["sums"] += fmt.Sprintf("%s  %s\n", sum(b), n)
				}
			}
		}
		at := filepath.Join(t.TempDir(), "f.tar.gz")
		o, _ := os.Create(at)
		defer o.Close()
		z := gzip.NewWriter(o)
		w := tar.NewWriter(z)
		for n, b := range f {
			_ = w.WriteHeader(&tar.Header{Name: "./" + n, Mode: 0o644, Size: int64(len(b))})
			_, _ = w.Write([]byte(b))
		}
		w.Close()
		z.Close()
		return at
	}
	to := t.TempDir()
	d, v, parts, err := unpack(make(nil), to)
	if err != nil || d != "some-dot" || v != "1.0.920" || !slices.Equal(parts, []string{"system.img", "initrd", "kernel"}) {
		t.Error(d, v, parts, err)
	}
	if b, _ := os.ReadFile(filepath.Join(to, "system.img")); string(b) != "a system" {
		t.Errorf("%q", b)
	}
	if _, err := os.Stat(filepath.Join(to, "busybox")); err == nil {
		t.Error("more was unpacked than is needed")
	}
	for want, change := range map[string]func(map[string]string) bool{
		"damaged":         func(f map[string]string) bool { f["initrd"] = "other"; return false },
		"missing":         func(f map[string]string) bool { delete(f, "kernel"); return false },
		"adds up":         func(f map[string]string) bool { f["sums"] = ""; return false },
		"not a file":      func(f map[string]string) bool { delete(f, "sums"); return false },
		"before Igor OS":  func(f map[string]string) bool { delete(f, "os"); return true },
		"which device":    func(f map[string]string) bool { f["device.env"] = ""; return true },
		"no start-up":     func(f map[string]string) bool { delete(f, "initrd"); return true },
		"system in it is": func(f map[string]string) bool { f["system.img.sum"] = sum("x"); return true },
	} {
		if _, _, _, err := unpack(make(change), t.TempDir()); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
}
