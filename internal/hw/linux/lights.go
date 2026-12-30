package linux

import (
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/bruhautomation/openigor/internal/hw"
)

// Strip is lights that take all their colors in one write: a file that wants red, green and blue of
// each, as hexadecimal digits.
type Strip struct {
	File  string
	N     int
	Front int               // the light at the front; from there they run clockwise
	Back  bool              // they run the other way
	Order string            // of the colors: rgb when empty
	First map[string]string // files beside it to write before anything else
}

type strip struct {
	Strip
	ready bool
}

// OpenStrip drives them.
func OpenStrip(s Strip) (hw.Ring, error) {
	if _, err := os.Stat(s.File); err != nil {
		return nil, err
	}
	if s.Order == "" {
		s.Order = "rgb"
	}
	return &strip{Strip: s}, nil
}

func (s *strip) Count() int { return s.N }

// place is which light of the chip's is number i from the front.
func place(i, front, n int, back bool) int {
	if back {
		i = -i
	}
	return ((front+i)%n + n) % n
}

func (s *strip) Set(c [][3]uint8) error {
	if !s.ready {
		var names []string
		for name := range s.First {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			_ = os.WriteFile(filepath.Join(filepath.Dir(s.File), name), []byte(s.First[name]), 0) // not every kernel has it
		}
		s.ready = true
	}
	b := make([]byte, 3*s.N)
	for i := range min(len(c), s.N) {
		at := 3 * place(i, s.Front, s.N, s.Back)
		for j := range 3 {
			b[at+j] = c[i][strings.IndexByte("rgb", s.Order[j])]
		}
	}
	return os.WriteFile(s.File, []byte(hex.EncodeToString(b)+"\n"), 0)
}

// lamp is one light of the kernel's own kind, of a single color.
type lamp struct {
	dir  string
	most int
}

// OpenLamp drives a single light by its name in /sys/class/leds.
func OpenLamp(name string) (hw.Ring, error) {
	dir := filepath.Join("/sys/class/leds", name)
	b, err := os.ReadFile(filepath.Join(dir, "max_brightness"))
	if err != nil {
		return nil, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	return lamp{dir, n}, err
}

func (l lamp) Count() int { return 1 }

func (l lamp) Set(c [][3]uint8) error {
	return os.WriteFile(filepath.Join(l.dir, "brightness"), []byte(strconv.Itoa(int(max(c[0][0], c[0][1], c[0][2]))*l.most/255)), 0)
}

// Step is something written to a file.
type Step struct {
	File  string `yaml:"file"`
	Value string `yaml:"value"`
}

// Shutter is a button that cuts the microphones off, with a light the program cannot fake.
type Shutter struct {
	State  string // a file that holds 1 while they are cut off
	Cut    []Step // what cuts them off; none when only the button can
	Listen []Step // and what gives them back
}

type shutter struct{ Shutter }

// OpenShutter watches it.
func OpenShutter(s Shutter) (hw.Shutter, error) {
	if _, err := os.Stat(s.State); err != nil {
		return nil, err
	}
	return shutter{s}, nil
}

// OpenSwitch watches a mute button that the kernel shows as a switch of an input device. Only the button
// moves it.
func OpenSwitch(name string) (hw.Shutter, error) {
	for _, p := range Inputs(name) {
		if f, err := os.Open(p); err == nil {
			s := toggle{f}
			if _, err := s.Muted(); err == nil {
				return s, nil
			}
			f.Close()
		}
	}
	return nil, os.ErrNotExist
}

type toggle struct{ f *os.File }

func (s toggle) Muted() (bool, error) {
	var bits [2]byte // EVIOCGSW: how the switches stand; SW_MUTE_DEVICE is number 14
	if _, _, no := unix.Syscall(unix.SYS_IOCTL, s.f.Fd(), 2<<30|uintptr(len(bits))<<16|'E'<<8|0x1b, uintptr(unsafe.Pointer(&bits[0]))); no != 0 {
		return false, no
	}
	return bits[1]&(1<<6) != 0, nil
}

func (toggle) Mute(bool) error { return errors.ErrUnsupported }

func (s shutter) Muted() (bool, error) {
	b, err := os.ReadFile(s.State)
	return strings.TrimSpace(string(b)) == "1", err
}

func (s shutter) Mute(on bool) error {
	steps := s.Listen
	if on {
		steps = s.Cut
	}
	if len(steps) == 0 {
		return errors.ErrUnsupported
	}
	for _, p := range steps {
		if err := os.WriteFile(p.File, []byte(p.Value), 0); err != nil {
			return err
		}
		time.Sleep(20 * time.Millisecond)
	}
	return nil
}
