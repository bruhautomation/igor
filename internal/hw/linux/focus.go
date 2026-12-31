package linux

import (
	"errors"
	"fmt"
	"runtime"
	"slices"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Lens is a camera's motor for the focus, on a MediaTek kernel made for Android. Its driver parks the
// lens gently when it is closed.
type Lens struct {
	Path  string `yaml:"path"`
	Motor string `yaml:"motor"` // which of the kernel's drivers it has
	Far   int    `yaml:"far"`   // where far things are sharp
	Near  int    `yaml:"near"`  // and near ones
}

const (
	lensMotor = 0x4020410A // AFIOC_S_SETDRVNAME
	lensMove  = 0x40044101 // AFIOC_T_MOVETO
)

// Check finds what cannot be right.
func (l Lens) Check() error {
	if l == (Lens{}) {
		return nil
	}
	if l.Path == "" || l.Motor == "" || len(l.Motor) > 31 {
		return errors.New("its lens needs a path and a motor")
	}
	if l.Far < 0 || l.Near > 1023 || l.Far >= l.Near {
		return errors.New("its lens needs far and near, of 0 to 1023")
	}
	return nil
}

type motor struct{ fd int }

func (l Lens) open() (*motor, error) {
	fd, err := unix.Open(l.Path, unix.O_RDWR|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", l.Path, err)
	}
	name := new([32]byte)
	copy(name[:31], l.Motor)
	err = ask(fd, lensMotor, unsafe.Pointer(name))
	runtime.KeepAlive(name)
	if err != nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("the lens: %w", err)
	}
	return &motor{fd}, nil
}

func (l *motor) move(to int) error {
	if _, _, e := unix.Syscall(unix.SYS_IOCTL, uintptr(l.fd), lensMove, uintptr(to)); e != 0 {
		return e
	}
	return nil
}

func (l *motor) close() { _ = unix.Close(l.fd) }

// sharpness is how much detail is in the middle of a picture, whatever its light.
func (c Camera) sharpness(raw []byte) float64 {
	w, h, row, green := c.Size[0], c.Size[1], c.row(), 1
	if c.First[0] == 'g' {
		green = 0
	}
	const wide = 8 // points: finer than this is mostly noise
	var steps, light float64
	n := 0
	for y := h / 4 &^ 1; y < h*3/4; y += 4 {
		line := raw[y*row:]
		last := 0
		for x := w / 4 &^ 7; x+wide <= w*3/4; x += wide {
			is := 0
			for i := 0; i < wide; i += 2 {
				is += point(line, x+i+green)
			}
			if x > w/4 {
				d := float64(is - last)
				steps += d * d
			}
			last = is
			light += float64(is - wide/2*c.Black)
			n++
		}
	}
	mean := max(light/float64(max(n, 1)), 1)
	return steps / float64(max(n, 1)) / (mean * mean) * 1e4
}

// focuser finds where the lens has to stand: a step at a time to where it gets sharper, until it gets less
// sharp again, and then between the steps. After that it only starts again when the view changes.
type focuser struct {
	Camera
	move  func(to int)
	at    int
	pause int // pictures that still show the way there
	seen  []spot
	busy  bool
	level float64 // the sharpness it was left at, 0 when it is not known
	off   int     // for how many pictures it has been another
}

type spot struct {
	at int
	is float64
}

func (f *focuser) rest() int { return f.Lens.Far + (f.Lens.Near-f.Lens.Far)/3 }

func (f *focuser) begin() {
	if f.at == 0 { // the first time
		f.at = f.rest()
	}
	f.busy, f.seen, f.off = true, nil, 0
	f.to(f.at)
}

func (f *focuser) to(at int) { f.at, f.pause = at, 1; f.move(at) }

// look measures a picture and says whether it is as sharp as it gets.
func (f *focuser) look(raw []byte) bool {
	if f.pause > 0 {
		f.pause--
		return false
	}
	is := f.sharpness(raw)
	like := f.level > 0 && is > f.level*.7 && is < f.level*1.4
	if !f.busy {
		if f.level == 0 {
			f.level = is
		} else if like {
			f.off = 0
		} else if f.off++; f.off > 5 {
			f.busy, f.seen = true, nil
			return false
		}
		return true
	}
	if f.seen == nil && f.off == 0 && like { // where it was left is still right
		f.busy = false
		return true
	}
	f.off = 0
	i, _ := slices.BinarySearchFunc(f.seen, f.at, func(s spot, at int) int { return s.at - at })
	f.seen = slices.Insert(f.seen, i, spot{f.at, is})
	best, least := 0, 0
	for i, s := range f.seen {
		if s.is > f.seen[best].is {
			best = i
		}
		if s.is < f.seen[least].is {
			least = i
		}
	}
	b, step := f.seen[best], max((f.Lens.Near-f.Lens.Far)/7, 1)
	if best == len(f.seen)-1 && b.at < f.Lens.Near {
		f.to(min(b.at+step, f.Lens.Near))
		return false
	}
	if best == 0 && b.at > f.Lens.Far {
		f.to(max(b.at-step, f.Lens.Far))
		return false
	}
	end := b.at
	if best > 0 && best < len(f.seen)-1 { // the top of the curve through three of them
		l, r := f.seen[best-1], f.seen[best+1]
		dl, dr := float64(b.at-l.at), float64(r.at-b.at)
		if d := dl*(b.is-r.is) + dr*(b.is-l.is); d > 0 {
			end += int(.5 * (dr*dr*(b.is-l.is) - dl*dl*(b.is-r.is)) / d)
		}
	}
	if b.is < f.seen[least].is*1.1 { // nothing to be seen that could be sharp
		end = f.rest()
	}
	f.busy, f.level = false, 0
	f.to(end)
	return false
}
