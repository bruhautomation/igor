package linux

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/bruhautomation/openigor/internal/hw"
)

// The kernel's own display interface, without a library: two buffers, shown in turn, each swapped in
// while the panel is between pictures, so nothing tears.

type drmRes struct {
	fbs, crtcs, conns, encs     uint64
	nFbs, nCrtcs, nConns, nEncs uint32
	minW, maxW, minH, maxH      uint32
}

type drmMode struct {
	clock                                         uint32
	hdisplay, hsyncStart, hsyncEnd, htotal, hskew uint16
	vdisplay, vsyncStart, vsyncEnd, vtotal, vscan uint16
	vrefresh, flags, kind                         uint32
	name                                          [32]byte
}

type drmCrtc struct {
	conns                                  uint64
	nConns, id, fb, x, y, gamma, modeValid uint32
	mode                                   drmMode
}

type drmConn struct {
	encs, modes, props, values                          uint64
	nModes, nProps, nEncs, enc, id, kind, kindID, state uint32
	mmW, mmH, subpixel, pad                             uint32
}

type drmEnc struct{ id, kind, crtc, possible, clones uint32 }

type drmDumb struct {
	h, w, bpp, flags, handle, pitch uint32
	size                            uint64
}

type drmMap struct {
	handle, pad uint32
	offset      uint64
}

type drmFB struct{ id, w, h, pitch, bpp, depth, handle uint32 }

type drmFlip struct {
	crtc, fb, flags, reserved uint32
	user                      uint64
}

func drmCall[T any](fd int, nr uintptr, arg *T) error {
	req := uintptr(3)<<30 | unsafe.Sizeof(*arg)<<16 | 'd'<<8 | nr
	for {
		_, _, e := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), req, uintptr(unsafe.Pointer(arg)))
		if e == 0 {
			return nil
		}
		if e != unix.EINTR && e != unix.EAGAIN {
			return e
		}
	}
}

type drm struct {
	fd         int
	crtc, conn uint32
	mode       drmMode
	w, h       int
	pages      [2]page
	fbs        [2]drmFB
	maps       [2][]byte
	back       int
	ready      chan bool
	flips      sync.WaitGroup
	off        bool
}

// OpenDRM takes a display card. path may be a pattern; the first card with a lit panel is used.
func OpenDRM(path string) (hw.Screen, error) {
	if path == "" {
		path = "/dev/dri/card*"
	}
	cards, _ := filepath.Glob(path)
	err := errors.New("no display card at " + path)
	for _, c := range cards {
		d := &drm{fd: -1, ready: make(chan bool, 1)}
		if d.fd, err = unix.Open(c, unix.O_RDWR|unix.O_CLOEXEC|unix.O_NONBLOCK, 0); err != nil {
			err = fmt.Errorf("opening %s: %w", c, err)
			continue
		}
		if err = d.start(); err == nil {
			return d, nil
		}
		err = fmt.Errorf("%s: %w", c, err)
		d.Close()
	}
	return nil, err
}

func (d *drm) Size() (int, int) { return d.w, d.h }

func (d *drm) start() error {
	if err := d.find(); err != nil {
		return err
	}
	d.w, d.h = int(d.mode.hdisplay), int(d.mode.vdisplay)
	for i := range d.pages {
		dumb := drmDumb{w: uint32(d.w), h: uint32(d.h), bpp: 32}
		if err := drmCall(d.fd, 0xB2, &dumb); err != nil {
			return fmt.Errorf("making a buffer: %w", err)
		}
		d.fbs[i] = drmFB{w: dumb.w, h: dumb.h, pitch: dumb.pitch, bpp: 32, depth: 24, handle: dumb.handle}
		if err := drmCall(d.fd, 0xAE, &d.fbs[i]); err != nil {
			return fmt.Errorf("adding a buffer: %w", err)
		}
		at := drmMap{handle: dumb.handle}
		if err := drmCall(d.fd, 0xB3, &at); err != nil {
			return fmt.Errorf("finding a buffer: %w", err)
		}
		b, err := unix.Mmap(d.fd, int64(at.offset), int(dumb.size), unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
		if err != nil {
			return fmt.Errorf("mapping a buffer: %w", err)
		}
		d.maps[i] = b
		d.pages[i] = page{pix: words32(b), stride: int(dumb.pitch) / 4, whole: true}
	}
	if err := d.set(0); err != nil {
		return fmt.Errorf("lighting the panel: %w", err)
	}
	d.back = 1
	d.ready <- true
	return nil
}

func (d *drm) find() error {
	var res drmRes
	if err := drmCall(d.fd, 0xA0, &res); err != nil {
		return fmt.Errorf("asking the card: %w", err)
	}
	if res.nConns == 0 || res.nCrtcs == 0 {
		return errors.New("the card has no panel")
	}
	crtcs, conns := make([]uint32, res.nCrtcs), make([]uint32, res.nConns)
	ask := drmRes{nCrtcs: res.nCrtcs, nConns: res.nConns,
		crtcs: uint64(uintptr(unsafe.Pointer(&crtcs[0]))), conns: uint64(uintptr(unsafe.Pointer(&conns[0])))}
	err := drmCall(d.fd, 0xA0, &ask)
	runtime.KeepAlive(crtcs)
	runtime.KeepAlive(conns)
	if err != nil {
		return fmt.Errorf("asking the card: %w", err)
	}
	for _, id := range conns {
		c := drmConn{id: id}
		if drmCall(d.fd, 0xA7, &c) != nil || c.state != 1 || c.nModes == 0 {
			continue
		}
		modes, encs := make([]drmMode, c.nModes), make([]uint32, max(c.nEncs, 1))
		again := drmConn{id: id, nModes: c.nModes, nEncs: c.nEncs,
			modes: uint64(uintptr(unsafe.Pointer(&modes[0]))), encs: uint64(uintptr(unsafe.Pointer(&encs[0])))}
		err := drmCall(d.fd, 0xA7, &again)
		runtime.KeepAlive(modes)
		runtime.KeepAlive(encs)
		if err != nil {
			continue
		}
		d.conn, d.mode = id, modes[0]
		for _, m := range modes {
			if m.kind&8 != 0 { // preferred
				d.mode = m
				break
			}
		}
		enc := drmEnc{id: again.enc}
		if enc.id != 0 && drmCall(d.fd, 0xA6, &enc) == nil && enc.crtc != 0 {
			d.crtc = enc.crtc
			return nil
		}
		for _, e := range encs {
			enc = drmEnc{id: e}
			if e == 0 || drmCall(d.fd, 0xA6, &enc) != nil {
				continue
			}
			for i, crtc := range crtcs {
				if enc.possible&(1<<i) != 0 {
					d.crtc = crtc
					return nil
				}
			}
		}
	}
	return errors.New("the card has no lit panel")
}

func (d *drm) set(n int) error {
	conn := []uint32{d.conn}
	c := drmCrtc{conns: uint64(uintptr(unsafe.Pointer(&conn[0]))), nConns: 1, id: d.crtc, fb: d.fbs[n].id, modeValid: 1, mode: d.mode}
	err := drmCall(d.fd, 0xA2, &c)
	runtime.KeepAlive(conn)
	return err
}

func (d *drm) Show(c *image.RGBA, changed []image.Rectangle, t hw.Turn) error {
	for i := range d.pages {
		d.pages[i].spoil(changed, t)
	}
	d.pages[d.back].paint(c, d.w, d.h, true)
	if d.off { // nothing is shown, so there is no picture to wait for
		time.AfterFunc(100*time.Millisecond, func() { d.tell() })
		return nil
	}
	flip := drmFlip{crtc: d.crtc, fb: d.fbs[d.back].id, flags: 1}
	for try := 0; ; try++ {
		err := drmCall(d.fd, 0xB0, &flip)
		if err == nil {
			break
		}
		if errors.Is(err, unix.EBUSY) && try < 20 {
			time.Sleep(4 * time.Millisecond)
			continue
		}
		return fmt.Errorf("showing a frame: %w", err)
	}
	d.back ^= 1
	d.flips.Add(1)
	go d.wait()
	return nil
}

func (d *drm) tell() {
	select {
	case d.ready <- true:
	default:
	}
}

// wait is told by the card when the frame is on the glass.
func (d *drm) wait() {
	defer d.flips.Done()
	fds := []unix.PollFd{{Fd: int32(d.fd), Events: unix.POLLIN}}
	buf := make([]byte, 1024)
	for end := time.Now().Add(150 * time.Millisecond); time.Now().Before(end); {
		if n, err := unix.Poll(fds, 50); n == 0 || err == unix.EINTR {
			continue
		} else if err != nil {
			break
		}
		if n, _ := unix.Read(d.fd, buf); n >= 8 && binary.LittleEndian.Uint32(buf) == 2 {
			break
		}
	}
	d.tell()
}

func (d *drm) Ready() <-chan bool { return d.ready }

// Power puts the panel out or lights it with what it showed last.
func (d *drm) Power(on bool) error {
	if on != d.off {
		return nil
	}
	d.flips.Wait()
	d.off = !on
	if on {
		d.pages[0].whole, d.pages[1].whole = true, true
		return d.set(d.back ^ 1)
	}
	c := drmCrtc{id: d.crtc}
	return drmCall(d.fd, 0xA2, &c)
}

func (d *drm) Close() error {
	d.flips.Wait()
	for i, b := range d.maps {
		if b != nil {
			_ = unix.Munmap(b)
			d.maps[i] = nil
		}
	}
	if d.fd >= 0 {
		_ = unix.Close(d.fd)
		d.fd = -1
	}
	return nil
}
