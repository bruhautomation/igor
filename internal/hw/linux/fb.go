package linux

import (
	"errors"
	"fmt"
	"image"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/bruhautomation/openigor/internal/hw"
)

// The older way to a panel: one long picture in memory, of which the panel shows a part. With room for two, one is
// painted while the other shows, and moving the part swaps them.

type fbBits struct{ offset, length, right uint32 }

type fbVar struct {
	w, h, allW, allH, x, y, bits, gray      uint32
	red, green, blue, clear                 fbBits
	other, activate, mmH, mmW, accel, clock uint32
	left, right, upper, lower, hsync, vsync uint32
	sync, vmode, rotate, colorspace         uint32
	reserved                                [4]uint32
}

type fbFix struct {
	id                    [16]byte
	start                 uintptr
	size, kind, aux, look uint32
	xStep, yStep, yWrap   uint16
	line                  uint32
	mmio                  uintptr
	mmioLen, accel        uint32
	can                   uint16
	reserved              [2]uint16
}

const (
	fbGetVar, fbSetVar, fbGetFix = 0x4600, 0x4601, 0x4602
	fbPan, fbBlank               = 0x4606, 0x4611
	fbFrame                      = time.Second / 60
)

func fbCall[T any](fd int, nr uintptr, arg *T) error {
	for {
		_, _, e := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), nr, uintptr(unsafe.Pointer(arg)))
		if e == 0 {
			return nil
		}
		if e != unix.EINTR {
			return e
		}
	}
}

// fbCard is what the kernel does; a test puts its own in the place.
type fbCard interface {
	pan(v *fbVar) error
	blank(level uintptr) error
	close() error
}

type fbFile struct {
	fd  int
	mem []byte
}

func (f *fbFile) pan(v *fbVar) error { return fbCall(f.fd, fbPan, v) }
func (f *fbFile) blank(level uintptr) error {
	if _, _, e := unix.Syscall(unix.SYS_IOCTL, uintptr(f.fd), fbBlank, level); e != 0 {
		return e
	}
	return nil
}
func (f *fbFile) close() error { return errors.Join(unix.Munmap(f.mem), unix.Close(f.fd)) }

type fb struct {
	mu    sync.Mutex
	card  fbCard
	v     fbVar
	w, h  int
	swap  bool // blue is in the lowest byte
	pages []page
	back  int
	last  time.Time
	ready chan bool
	off   bool
}

// OpenFB takes a panel the kernel offers as a framebuffer.
func OpenFB(path string) (hw.Screen, error) {
	if path == "" {
		path = "/dev/fb0"
	}
	fd, err := unix.Open(path, unix.O_RDWR|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", path, err)
	}
	var v fbVar
	var fix fbFix
	if err = fbCall(fd, fbGetVar, &v); err == nil && v.bits != 32 {
		v.bits = 32
		err = fbCall(fd, fbSetVar, &v)
	}
	if err == nil {
		err = fbCall(fd, fbGetFix, &fix)
	}
	if err != nil {
		unix.Close(fd)
		return nil, fmt.Errorf("asking %s: %w", path, err)
	}
	mem, err := unix.Mmap(fd, 0, int(fix.size), unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		unix.Close(fd)
		return nil, fmt.Errorf("mapping %s: %w", path, err)
	}
	card := &fbFile{fd, mem}
	s, err := newFB(card, v, int(fix.line), mem)
	if err != nil {
		card.close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

func newFB(card fbCard, v fbVar, line int, mem []byte) (*fb, error) {
	f := &fb{card: card, v: v, w: int(v.w), h: int(v.h), swap: v.blue.offset == 0, ready: make(chan bool, 1)}
	switch {
	case v.bits != 32 || v.green.offset != 8 || v.red.offset+v.blue.offset != 16:
		return nil, fmt.Errorf("its colors are not laid out as expected: %d bits, %d %d %d", v.bits, v.red.offset, v.green.offset, v.blue.offset)
	case f.w == 0 || f.h == 0 || line < f.w*4 || line%4 != 0 || len(mem) < line*f.h:
		return nil, fmt.Errorf("its picture is not laid out as expected: %dx%d, %d bytes a line, %d in all", v.w, v.h, line, len(mem))
	}
	size := line * f.h
	for i := 0; i < 2 && (i+1)*size <= len(mem) && (i+1)*f.h <= max(int(v.allH), f.h); i++ {
		f.pages = append(f.pages, page{pix: words32(mem[i*size : (i+1)*size]), stride: line / 4, whole: true})
	}
	f.back = len(f.pages) - 1
	f.v.x, f.v.activate = 0, 0
	f.ready <- true
	return f, nil
}

func (f *fb) Size() (int, int) { return f.w, f.h }

func (f *fb) Show(c *image.RGBA, changed []image.Rectangle, t hw.Turn) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.pages {
		f.pages[i].spoil(changed, t)
	}
	f.pages[f.back].paint(c, f.w, f.h, f.swap)
	if f.off {
		time.AfterFunc(100*time.Millisecond, f.tell)
		return nil
	}
	f.v.y = uint32(f.back * f.h)
	if err := f.card.pan(&f.v); err != nil {
		return fmt.Errorf("showing a frame: %w", err)
	}
	if len(f.pages) > 1 {
		f.back ^= 1
	}
	// Some drivers come back when the picture shows, some at once: what was shown may be on the glass one picture longer.
	wait := max(fbFrame-time.Since(f.last), 0)
	f.last = time.Now().Add(wait)
	time.AfterFunc(wait, f.tell)
	return nil
}

func (f *fb) tell() {
	select {
	case f.ready <- true:
	default:
	}
}

func (f *fb) Ready() <-chan bool { return f.ready }

// Power puts the panel out or lights it with what it showed last.
func (f *fb) Power(on bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if on != f.off {
		return nil
	}
	level := uintptr(4) // everything off
	if on {
		level = 0
	}
	if err := f.card.blank(level); err != nil {
		return err
	}
	f.off = !on
	if on {
		for i := range f.pages {
			f.pages[i].whole = true
		}
		return f.card.pan(&f.v)
	}
	return nil
}

func (f *fb) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.card.close()
}
