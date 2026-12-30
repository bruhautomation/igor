package linux

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestStrip(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "frame")
	_ = os.WriteFile(file, nil, 0o644)
	_ = os.WriteFile(filepath.Join(dir, "animation"), []byte("1"), 0o644)
	r, err := OpenStrip(Strip{File: file, N: 4, Front: 3, Order: "grb", First: map[string]string{"animation": "0"}})
	if err != nil || r.Count() != 4 {
		t.Fatal(err)
	}
	if err := r.Set([][3]uint8{{1, 2, 3}, {4, 5, 6}, {7, 8, 9}, {10, 11, 12}}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(file)
	if got, want := string(b), "050406"+"080709"+"0b0a0c"+"020103"+"\n"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "animation")); string(b) != "0" {
		t.Errorf("the kernel's own show goes on: %q", b)
	}
	if place(1, 0, 4, true) != 3 {
		t.Error("the other way round, the second light is the last")
	}
}

func TestShutter(t *testing.T) {
	dir := t.TempDir()
	state := filepath.Join(dir, "state")
	_ = os.WriteFile(state, []byte("0\n"), 0o644)
	s, err := OpenShutter(Shutter{State: state, Cut: []Step{{state, "1\n"}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Mute(true); err != nil {
		t.Fatal(err)
	}
	if on, _ := s.Muted(); !on {
		t.Error("it is not muted")
	}
	if err := s.Mute(false); !errors.Is(err, errors.ErrUnsupported) {
		t.Error("only the button gives them back, and it said", err)
	}
}
