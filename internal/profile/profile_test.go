package profile

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const devices = "../../devices"

func TestDevices(t *testing.T) {
	dirs, _ := filepath.Glob(devices + "/*/device.yaml")
	if len(dirs) == 0 {
		t.Fatal("no devices")
	}
	for _, d := range dirs {
		if _, err := Read(filepath.Dir(d)); err != nil {
			t.Error(err)
		}
	}
}

// Shared code never names a device or its chip. This is the rule that keeps adding a device to adding a
// folder.
func TestNoDeviceInSharedCode(t *testing.T) {
	var names []string
	dirs, _ := filepath.Glob(devices + "/*")
	for _, d := range dirs {
		f, err := Read(d)
		if err != nil {
			continue
		}
		names = append(names, regexp.QuoteMeta(f.ID), regexp.QuoteMeta(f.Maker))
		if f.Chip != "" {
			names = append(names, regexp.QuoteMeta(f.Chip))
		}
		for _, w := range strings.Split(f.ID, "-") {
			if regexp.MustCompile(`\d`).MatchString(w) {
				names = append(names, w)
			}
		}
	}
	any := regexp.MustCompile(`(?i)\b(` + strings.Join(names, "|") + `)\b`)
	for _, root := range []string{"..", "../../cmd", "../../base"} {
		_ = filepath.WalkDir(root, func(p string, e os.DirEntry, err error) error {
			if err != nil || e.IsDir() && e.Name() == "third_party" {
				return filepath.SkipDir
			}
			if e.IsDir() || strings.HasSuffix(p, "_test.go") || strings.HasSuffix(p, ".ttf") {
				return nil
			}
			b, _ := os.ReadFile(p)
			for i, line := range strings.Split(string(b), "\n") {
				if m := any.FindString(line); m != "" {
					t.Errorf("%s:%d names a device: %q", p, i+1, m)
				}
			}
			return nil
		})
	}
}

// A sensor that is there and was never measured is described and left alone; half an answer is an error.
func TestUnmeasuredMotion(t *testing.T) {
	src, err := os.ReadFile("../../devices/vizio-xr6m10/device.yaml")
	if err != nil {
		t.Fatal(err)
	}
	try := func(to string) (*File, error) {
		d := filepath.Join(t.TempDir(), "vizio-xr6m10")
		_ = os.Mkdir(d, 0o755)
		s := strings.Replace(string(src), "right: -x, up: y", to, 1)
		if s == string(src) {
			t.Fatal("the line to change is gone")
		}
		_ = os.WriteFile(filepath.Join(d, "device.yaml"), []byte(s), 0o644)
		return Read(d)
	}
	if _, err := try("right: unknown, up: unknown"); err != nil {
		t.Error(err)
	}
	if _, err := try("right: unknown, up: y"); err == nil {
		t.Error("half an answer passed")
	}
	if _, err := try("right: left, up: y"); err == nil {
		t.Error("a direction that is none passed")
	}
}
