package main

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// kept writes a copy of the settings as keep does.
func kept(t *testing.T, path, set string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := gzip.NewWriter(f)
	w := tar.NewWriter(z)
	for name, is := range map[string]string{"./identity.json": "{}", "./settings.json": set} {
		_ = w.WriteHeader(&tar.Header{Name: name, Size: int64(len(is)), Mode: 0o600})
		_, _ = w.Write([]byte(is))
	}
	_ = w.Close()
	_ = z.Close()
	_ = f.Close()
}

func TestLook(t *testing.T) {
	dir := t.TempDir()
	if c, b, ok := look(dir); ok || c != ([3]uint8{0x0e, 0xf0, 0x78}) || b != .7 {
		t.Errorf("without settings: %v %v %v", c, b, ok)
	}
	kept(t, filepath.Join(dir, "state.old"), `{"lights.color":"blue","lights.bright":40}`)
	if c, b, ok := look(dir); !ok || c != ([3]uint8{0x3c, 0x82, 0xff}) || b != .4 {
		t.Errorf("from the older copy: %v %v %v", c, b, ok)
	}
	kept(t, filepath.Join(dir, "state.tgz"), `{"lights.color":"#102030","lights.on":false}`)
	if c, b, ok := look(dir); !ok || c != ([3]uint8{0x10, 0x20, 0x30}) || b != 0 {
		t.Errorf("a color of one's own, and lights that are off: %v %v %v", c, b, ok)
	}
	_ = os.WriteFile(filepath.Join(dir, "state.tgz"), []byte("half"), 0o600)
	if c, _, ok := look(dir); !ok || c != ([3]uint8{0x3c, 0x82, 0xff}) {
		t.Errorf("a broken copy: %v %v", c, ok)
	}
}

func TestStrip(t *testing.T) {
	s, err := strip([]string{"/sys/x/frame", "12", "5", "true", "grb", "boot_animation=0"})
	if err != nil || s.File != "/sys/x/frame" || s.N != 12 || s.Front != 5 || !s.Back || s.Order != "grb" || s.First["boot_animation"] != "0" {
		t.Errorf("%+v %v", s, err)
	}
	for _, w := range [][]string{{"/f", "12"}, {"/f", "x", "0", "false", "rgb"}, {"/f", "0", "0", "false", "rgb"}, {"/f", "12", "0", "false", "rgb", "../a=1"}, {"/f", "12", "0", "false", "rgb", "a"}} {
		if _, err := strip(w); err == nil {
			t.Errorf("%v is taken", w)
		}
	}
}

type drawn struct {
	mu sync.Mutex
	f  [][][3]uint8
}

func (d *drawn) Count() int { return 12 }
func (d *drawn) Set(c [][3]uint8) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.f = append(d.f, append([][3]uint8{}, c...))
	return nil
}

func TestRing(t *testing.T) {
	dir := t.TempDir()
	d, taken, done := &drawn{}, make(chan struct{}), make(chan error)
	go func() { done <- ring(d, dir, time.Now().Add(-10*time.Second), taken) }()
	time.Sleep(300 * time.Millisecond)
	kept(t, filepath.Join(dir, "state.tgz"), `{"lights.color":"red"}`) // the storage is there now
	time.Sleep(1800 * time.Millisecond)
	close(taken)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	first, last := d.f[5][0], d.f[len(d.f)-1][0]
	if first[1] <= first[0] || last[0] <= last[1] {
		t.Errorf("from green to red it went from %v to %v", first, last)
	}
	n := len(d.f)
	time.Sleep(100 * time.Millisecond)
	if len(d.f) != n {
		t.Error("it goes on after it was taken")
	}
	// Nobody takes it: it ends by itself, dark.
	d = &drawn{}
	if err := ring(d, dir, time.Now().Add(-75*time.Second), make(chan struct{})); err != nil {
		t.Fatal(err)
	}
	for _, c := range d.f[len(d.f)-1] {
		if c != ([3]uint8{}) {
			t.Errorf("it leaves %v on", c)
		}
	}
}
