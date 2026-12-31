package linux

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/bruhautomation/openigor/internal/hw"
)

// Inputs finds the input devices whose name holds one of the words.
func Inputs(names ...string) (out []string) {
	all, _ := filepath.Glob("/sys/class/input/event*/device/name")
	for _, p := range all {
		b, _ := os.ReadFile(p)
		have := strings.ToLower(strings.TrimSpace(string(b)))
		for _, n := range names {
			if n != "" && strings.Contains(have, strings.ToLower(n)) {
				out = append(out, "/dev/input/"+strings.Split(p, "/")[4])
				break
			}
		}
	}
	return out
}

type event struct {
	at         time.Time
	kind, code uint16
	value      int32
}

func decode(b []byte) (out []event) {
	size := int(unsafe.Sizeof(unix.Timeval{})) + 8
	now := time.Now()
	for ; len(b) >= size; b = b[size:] {
		e, at := b[size-8:], now
		var tv unix.Timeval // when it happened. How fast a finger is depends on it, and this may be read much later
		copy(unsafe.Slice((*byte)(unsafe.Pointer(&tv)), size-8), b)
		if late := now.Sub(time.Unix(int64(tv.Sec), int64(tv.Usec)*1000)); late > 0 && late < time.Second {
			at = now.Add(-late)
		}
		out = append(out, event{at: at, kind: binary.LittleEndian.Uint16(e), code: binary.LittleEndian.Uint16(e[2:]), value: int32(binary.LittleEndian.Uint32(e[4:]))})
	}
	return out
}

// Axes is how a touch panel's numbers become the screen's.
type Axes struct {
	Swap         bool
	FlipX, FlipY bool
	Width        int // the panel's, in pixels
	Height       int
	MaxX, MaxY   int // the touch panel's largest numbers; 0 when they are pixels already
}

func (a Axes) put(x, y int) (int, int) {
	if a.MaxX > 0 {
		x = x * a.Width / (a.MaxX + 1)
	}
	if a.MaxY > 0 {
		y = y * a.Height / (a.MaxY + 1)
	}
	if a.Swap {
		x, y = y, x
	}
	if a.FlipX {
		x = a.Width - 1 - x
	}
	if a.FlipY {
		y = a.Height - 1 - y
	}
	return min(max(x, 0), a.Width-1), min(max(y, 0), a.Height-1)
}

// OpenTouch reads a multi-touch panel by the name the kernel gives it. It keeps looking when the panel
// is not there yet or goes away.
func OpenTouch(names []string, a Axes) <-chan hw.Touch {
	out := make(chan hw.Touch, 128)
	var reading sync.Map // each by itself: a kernel can list one that never says anything
	go func() {
		for {
			for _, path := range Inputs(names...) {
				if _, there := reading.LoadOrStore(path, true); there {
					continue
				}
				go func() {
					defer reading.Delete(path)
					if f, err := os.Open(path); err == nil {
						readTouch(f, a, out)
						f.Close()
					}
				}()
			}
			time.Sleep(time.Second)
		}
	}()
	return out
}

type slot struct {
	down, told, moved bool
	x, y              int
}

func readTouch(f *os.File, a Axes, out chan<- hw.Touch) {
	var slots [10]slot
	at, buf := 0, make([]byte, 4096)
	send := func(t hw.Touch) {
		if t.Phase == hw.Move { // a move that waits is an old one
			select {
			case out <- t:
			default:
			}
			return
		}
		out <- t
	}
	defer func() {
		for i, s := range slots {
			if s.told {
				x, y := a.put(s.x, s.y)
				send(hw.Touch{ID: i, Phase: hw.Up, X: x, Y: y, At: time.Now()})
			}
		}
	}()
	for {
		n, err := f.Read(buf)
		if err != nil {
			return
		}
		for _, e := range decode(buf[:n]) {
			s := &slots[at]
			switch {
			case e.kind == 3 && e.code == 0x2f: // which finger the next numbers are of
				at = min(max(int(e.value), 0), len(slots)-1)
			case e.kind == 3 && e.code == 0x39:
				s.down = e.value >= 0
			case e.kind == 3 && e.code == 0x35:
				s.x, s.moved = int(e.value), true
			case e.kind == 3 && e.code == 0x36:
				s.y, s.moved = int(e.value), true
			case e.kind == 0 && e.code == 0:
				for i := range slots {
					s := &slots[i]
					x, y := a.put(s.x, s.y)
					t := hw.Touch{ID: i, X: x, Y: y, At: e.at}
					switch {
					case s.down && !s.told:
						t.Phase = hw.Down
						send(t)
					case s.down && s.moved:
						t.Phase = hw.Move
						send(t)
					case !s.down && s.told:
						t.Phase = hw.Up
						send(t)
					}
					s.told, s.moved = s.down, false
				}
			}
		}
	}
}

// OpenKeys reads buttons. codes gives the kernel's number for each and our name for it.
func OpenKeys(names []string, codes map[uint16]string) <-chan hw.Key {
	out := make(chan hw.Key, 16)
	for _, path := range Inputs(names...) {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		go func() {
			defer f.Close()
			buf := make([]byte, 1024)
			for {
				n, err := f.Read(buf)
				if err != nil {
					return
				}
				for _, e := range decode(buf[:n]) {
					if name := codes[e.code]; e.kind == 1 && name != "" && e.value < 2 {
						out <- hw.Key{Name: name, Down: e.value == 1, At: e.at}
					}
				}
			}
		}()
	}
	return out
}

// buzzer is the kernel's force feedback, which is how it presents a vibration motor.
type buzzer struct {
	ask   chan time.Duration
	least time.Duration
}

// OpenBuzzer finds a vibration motor by name. least is how long it takes until anything is felt.
func OpenBuzzer(name string, least time.Duration) hw.Buzzer {
	b := &buzzer{least: least, ask: make(chan time.Duration, 1)}
	go func() {
		var f *os.File
		id, was := int16(-1), time.Duration(0)
		for d := range b.ask {
			if f == nil {
				for _, p := range Inputs(name) {
					f, _ = os.OpenFile(p, os.O_RDWR, 0)
				}
				if f == nil {
					continue
				}
				id = -1
			}
			if id < 0 || d != was {
				var e [48]byte // struct ff_effect, a rumble at full strength
				binary.LittleEndian.PutUint16(e[0:], 0x50)
				binary.LittleEndian.PutUint16(e[2:], uint16(id))
				binary.LittleEndian.PutUint16(e[10:], uint16(d.Milliseconds()))
				binary.LittleEndian.PutUint16(e[16:], 0xffff)
				if _, _, no := unix.Syscall(unix.SYS_IOCTL, f.Fd(), iow('E', 0x80, 48), uintptr(unsafe.Pointer(&e[0]))); no != 0 {
					f.Close()
					f = nil
					continue
				}
				id, was = int16(binary.LittleEndian.Uint16(e[2:])), d
			}
			ev := make([]byte, int(unsafe.Sizeof(unix.Timeval{}))+8)
			at := ev[len(ev)-8:]
			binary.LittleEndian.PutUint16(at, 0x15)
			binary.LittleEndian.PutUint16(at[2:], uint16(id))
			binary.LittleEndian.PutUint32(at[4:], 1)
			if _, err := f.Write(ev); err != nil {
				f.Close()
				f = nil
				continue
			}
			time.Sleep(d + 8*time.Millisecond)
		}
	}()
	return b
}

func (b *buzzer) Buzz(d time.Duration) {
	select {
	case b.ask <- b.least + d:
	default: // it shakes already
	}
}

func iow(group byte, nr, size uintptr) uintptr { return 1<<30 | size<<16 | uintptr(group)<<8 | nr }

func iowr(group byte, nr, size uintptr) uintptr { return 3<<30 | size<<16 | uintptr(group)<<8 | nr }

func number(path string) (float64, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	s := strings.TrimSpace(string(b))
	if h, ok := strings.CutPrefix(s, "0x"); ok {
		return hexadecimal(h)
	}
	return strconv.ParseFloat(s, 64)
}

// hexadecimal reads a number as some drivers print it: 32 bits, the highest of them the sign.
func hexadecimal(s string) (float64, error) {
	v, err := strconv.ParseUint(s, 16, 32)
	return float64(int32(v)), err
}
