package linux

import (
	"os"
	"path/filepath"
	"testing"
)

func TestKnobs(t *testing.T) {
	for _, k := range []Knob{{Name: "", Value: 1}, {Name: "A"}, {Name: "A", Value: 1.5}, {Name: "A", Value: []any{256}}, {Name: "A", Value: []any{}}, {Name: "A", Value: 1, From: "/run/bytes"}} {
		if k.Check() == nil {
			t.Errorf("%+v passed", k)
		}
	}
	for _, k := range []Knob{{Name: "A", Value: 1}, {Name: "A", Value: "On"}, {Name: "A", Value: []any{0, 255}}, {Name: "A", From: "/run/bytes"}} {
		if err := k.Check(); err != nil {
			t.Error(err)
		}
	}
}

func TestBytesIn(t *testing.T) {
	f := filepath.Join(t.TempDir(), "bytes")
	for in, n := range map[string]int{"0 255 7\n": 3, "12": 1, "": 0, "256": 0, "-1 2": 0, "a": 0} {
		if err := os.WriteFile(f, []byte(in), 0o600); err != nil {
			t.Fatal(err)
		}
		if v, err := bytesIn(f); len(v) != n || (err == nil) != (n > 0) {
			t.Errorf("%q gave %v, %v", in, v, err)
		}
	}
	if _, err := bytesIn(f + "x"); err == nil {
		t.Error("a file that is not there passed")
	}
}
