package main

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/hw/linux"
	"github.com/bruhautomation/openigor/internal/lights/start"
	"github.com/bruhautomation/openigor/internal/settings"
)

// strip reads what igorcheck -ring wrote when the system was built: the file, how many lights there are, which is
// at the front, whether they run the other way, the order of the colors, and what to write to other files first.
func strip(w []string) (s linux.Strip, err error) {
	if len(w) < 5 {
		return s, errors.New("ring <folder of the settings> <file> <lights> <front> <back> <order> [name=value ...]")
	}
	s.File, s.Order, s.First = w[0], w[4], map[string]string{}
	if s.N, err = strconv.Atoi(w[1]); err == nil {
		if s.Front, err = strconv.Atoi(w[2]); err == nil {
			s.Back, err = strconv.ParseBool(w[3])
		}
	}
	if err == nil && (s.N < 1 || s.N > 300) {
		err = fmt.Errorf("%d lights", s.N)
	}
	for _, f := range w[5:] {
		k, v, ok := strings.Cut(f, "=")
		if !ok || k != filepath.Base(k) {
			return s, fmt.Errorf("%q is not name=value", f)
		}
		s.First[k] = v
	}
	return s, err
}

// look is how the owner wants the ring: its color, and how bright, 0 when it is to stay dark. The settings are in
// the copy that keep made; there is none yet on a new device, and none to be read before the storage is there.
func look(dir string) (color [3]uint8, bright float64, ok bool) {
	tmp, err := os.MkdirTemp("", "ring")
	if err != nil {
		return
	}
	defer os.RemoveAll(tmp)
	for _, name := range []string{"state.tgz", "state.old"} {
		if unpack(filepath.Join(dir, name), tmp) == nil {
			ok = true
			break
		}
	}
	set, err := settings.Open(tmp, func(string) bool { return true })
	if err != nil {
		return color, 0, false
	}
	color, _ = set.Color("lights.color")
	if set.Is("lights.on") {
		bright = set.Num("lights.bright") / 100
	}
	return color, bright, ok
}

// unpack takes the settings, and nothing else, out of such a copy.
func unpack(path, dir string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	for r := tar.NewReader(z); ; {
		h, err := r.Next()
		if err != nil {
			return err
		}
		if filepath.Clean(h.Name) != "settings.json" {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(r, 1<<20))
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, "settings.json"), b, 0o600)
	}
}

// ring shows the start on the lights until igord takes them, or for as long as a start may take.
func ring(r hw.Ring, dir string, on time.Time, taken <-chan struct{}) error {
	color, bright, known := look(dir)
	to, much, asked := color, bright, time.Now()
	tick := time.NewTicker(start.Every)
	defer tick.Stop()
	for {
		now := time.Now()
		if !known && now.Sub(asked) > 500*time.Millisecond {
			asked = now
			if c, b, ok := look(dir); ok {
				to, much, known = c, b, true
			}
		}
		// It goes over to the owner's color, and does not jump.
		for i := range color {
			color[i] = uint8(int(color[i]) + near(int(to[i])-int(color[i])))
		}
		bright += (much - bright) * .12
		up, done := now.Sub(on), -1.
		if up > start.Longest {
			done = (up - start.Longest).Seconds()
		}
		f, over := start.Frame(color, bright, up.Seconds(), done, r.Count())
		if err := r.Set(f); err != nil {
			return err
		}
		if over {
			return nil
		}
		select {
		case <-taken:
			return nil
		case <-tick.C:
		}
	}
}

// near is an eighth of a way, but always a step as long as there is any left.
func near(d int) int {
	if d > 0 {
		return (d + 7) / 8
	}
	return (d - 7) / 8
}

func showRing(args []string) error {
	if len(args) < 2 {
		return errors.New("ring <folder of the settings> <lights>")
	}
	s, err := strip(args[1:])
	if err != nil {
		return err
	}
	on, ok := start.On()
	if !ok {
		return errors.New("the kernel does not say when it started")
	}
	taken, let, err := start.Give()
	if err != nil {
		return err
	}
	defer let()
	var r hw.Ring
	for i := 0; ; i++ { // the lights may come a moment later
		if r, err = linux.OpenStrip(s); err == nil {
			break
		}
		if i == 100 {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
	return ring(r, args[0], on, taken)
}
