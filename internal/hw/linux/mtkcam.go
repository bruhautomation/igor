package linux

import (
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// A camera on a MediaTek kernel made for Android, which has no V4L2 for it. The kernel's sensor driver powers
// the sensor and knows its registers; what receives the picture is set up from here, through the
// registers the kernel lets a program see. The way of a picture:
//
//	sensor -> front end (the lanes' electrical part) -> SENINF (makes lines of the lanes) -> CAMSV -> memory
//
// CAMSV writes the raw picture and does nothing else to it. Its memory comes from ION, and the chip's
// address translation is switched on for the writer each time before it starts: a wrong address is then
// stopped by it and cannot reach anybody else's memory.

const (
	sensorDoor  = "/dev/kd_camera_hw"
	receiveDoor = "/dev/camera-isp"
	memoryDoor  = "/dev/ion"

	sensorClock  = 0xC00C693C // KDIMGSENSORIOC_X_SET_MCLK_PLL
	sensorDo     = 0xC018690F // KDIMGSENSORIOC_X_FEATURECONCTROL
	sensorMode   = 0xC0186914 // KDIMGSENSORIOC_X_CONTROL
	translate    = 0x400C6B24 // ISP_LARB_MMU_CTL
	ionAlloc     = 0xC0204900
	ionShare     = 0xC0084904
	ionCustom    = 0xC0104906
	pictureHeap  = 10 // ION's heap for the picture hardware
	cameraWrites = 31 // the camera's writer in the list of what may use that memory

	// what the sensor's driver can be asked, ACDK_SENSOR_FEATURE_ENUM
	setExposure = 3004
	setGain     = 3006
	setPattern  = 3043
	setQuiet    = 3103
	setSending  = 3104
	setOpen     = 3105
	setClosed   = 3106
	setDriver   = 3107
)

// oneCamera: a device's cameras share the receiver.
var oneCamera sync.Mutex

// registers are a mapped part of the chip.
type registers []byte

func (r registers) at(o int) *uint32       { return (*uint32)(unsafe.Pointer(&r[o])) }
func (r registers) get(o int) uint32       { return atomic.LoadUint32(r.at(o)) }
func (r registers) put(o int, v uint32)    { atomic.StoreUint32(r.at(o), v) }
func (r registers) set(o int, bits uint32) { r.put(o, r.get(o)|bits) }

// field changes the bits from lo to hi.
func (r registers) field(o, hi, lo int, v uint32) {
	m := uint32(1<<(hi-lo+1)-1) << lo
	r.put(o, r.get(o)&^m|v<<lo&m)
}

type mtkCamera struct {
	Camera
	sensor, receiver, ion int
	front, lanes, writer  registers // front end, SENINF, CAMSV
	mem                   []byte    // two pictures
	addr                  [2]uint32
	now                   int // the one that is written
	raw                   []byte
	on                    bool // the sensor
	lens                  *motor
}

func ask(fd int, what uintptr, p unsafe.Pointer) error {
	for {
		_, _, e := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), what, uintptr(p))
		if e == 0 {
			return nil
		}
		if e != unix.EINTR {
			return e
		}
	}
}

func (c Camera) openMediatek() (_ source, err error) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		return nil, errors.New("this driver is for a processor of 64 bits")
	}
	oneCamera.Lock()
	v := &mtkCamera{Camera: c, sensor: -1, receiver: -1, ion: -1}
	defer func() {
		if err != nil {
			v.close()
		}
	}()
	// The order matters: a program that ends lets go of them in it, and the receiver has to go off before its memory does.
	for _, d := range []struct {
		fd   *int
		path string
	}{{&v.sensor, sensorDoor}, {&v.receiver, receiveDoor}, {&v.ion, memoryDoor}} {
		if *d.fd, err = unix.Open(d.path, unix.O_RDWR|unix.O_CLOEXEC, 0); err != nil {
			return nil, fmt.Errorf("%s: %w", d.path, err)
		}
	}
	for _, m := range []struct {
		to   *registers
		at   int64
		size int
	}{{&v.front, 0x11c10000, 0x6000}, {&v.lanes, 0x1a040000, 0x5000}, {&v.writer, 0x1a050000, 0x1000}} {
		b, err := unix.Mmap(v.receiver, m.at, m.size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
		if err != nil {
			return nil, fmt.Errorf("the camera's receiver: %w", err)
		}
		*m.to = b
	}
	if err := v.memory(); err != nil {
		return nil, fmt.Errorf("the camera's memory: %w", err)
	}
	if err := v.wake(); err != nil {
		return nil, fmt.Errorf("the camera's sensor does not answer: %w", err)
	}
	v.receive()
	if v.Lens.Path != "" { // a picture that is not sharp is better than none
		if v.lens, err = v.Lens.open(); err != nil {
			slog.Warn("The camera's lens does not move", "err", err)
		}
	}
	return v, nil
}

// clock gives the sensors their 24 MHz, or takes it away.
func (v *mtkCamera) clock(on byte) {
	for out := range byte(4) {
		q := [3]uint32{uint32(on), 24, uint32(out)}
		_ = ask(v.sensor, sensorClock, unsafe.Pointer(&q))
	}
}

// tell asks the sensor's driver for something that has one number.
func (v *mtkCamera) tell(what uint32, n uint64) error {
	para, size := new(uint64), new(uint32)
	*para, *size = n, 8
	if what == setDriver {
		*size = 4
	}
	q := struct {
		place, what uint32
		para        *uint64
		size        *uint32
	}{uint32(v.Place), what, para, size}
	err := ask(v.sensor, sensorDo, unsafe.Pointer(&q))
	runtime.KeepAlive(para)
	runtime.KeepAlive(size)
	return err
}

// wake powers the sensor and leaves it ready, but quiet.
func (v *mtkCamera) wake() error {
	v.clock(1)
	v.on = true
	if err := v.tell(setDriver, 0); err != nil {
		return err
	}
	if err := v.tell(setOpen, 0); err != nil {
		return err
	}
	q := struct {
		place, scenario uint32
		window, config  *[256]byte // it wants them and leaves them alone
	}{uint32(v.Place), 0, new([256]byte), new([256]byte)}
	if err := ask(v.sensor, sensorMode, unsafe.Pointer(&q)); err != nil {
		return err
	}
	return v.tell(setQuiet, 0)
}

// memory gets room for two pictures, and where the writer finds it.
func (v *mtkCamera) memory() error {
	one := (v.row()*v.Size[1] + 0xffff) &^ 0xffff
	a := struct {
		size, align   uint64
		heaps, flags  uint32
		handle, spare uint32
	}{uint64(2 * one), 4096, 1 << pictureHeap, 0, 0, 0}
	if err := ask(v.ion, ionAlloc, unsafe.Pointer(&a)); err != nil {
		return err
	}
	d := new([8]uint64) // ion_mm_data: the address of this for the camera's writer
	w := (*[16]uint32)(unsafe.Pointer(d))
	w[0], w[2], w[4] = 8, a.handle, cameraWrites
	q := struct {
		cmd uint64
		arg *[8]uint64
	}{1, d}
	if err := ask(v.ion, ionCustom, unsafe.Pointer(&q)); err != nil {
		return err
	}
	runtime.KeepAlive(d)
	if at := d[5]; at == 0 || (at+uint64(2*one))>>32 != 0 || d[6] < uint64(2*one) {
		return errors.New("it has no address the camera can use")
	}
	v.addr = [2]uint32{uint32(d[5]), uint32(d[5]) + uint32(one)}
	s := [2]uint32{a.handle, 0}
	if err := ask(v.ion, ionShare, unsafe.Pointer(&s)); err != nil {
		return err
	}
	defer unix.Close(int(s[1]))
	m, err := unix.Mmap(int(s[1]), 0, 2*one, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		return err
	}
	v.mem, v.raw = m, make([]byte, v.row()*v.Size[1])
	return nil
}

// receive sets up the way from the connector to CAMSV: the front end, SENINF and what joins the two.
func (v *mtkCamera) receive() {
	// The front end: lanes 0 and 1 of the first half and of the second have data, lane 2 of the first the clock.
	f := v.front
	for half := range 2 {
		o := v.Connector*0x2000 + half*0x1000
		f.field(o, 0, 0, 0) // D-PHY
		for _, lane := range []int{5, 8, 11} {
			clock := uint32(0)
			if half == 0 && lane == 11 {
				clock = 1
			}
			f.field(o, lane, lane, clock)
			f.field(o, lane+1, lane+1, 1)
		}
		f.set(o+0xa8, 7) // the byte clocks turned over
		for _, equalizer := range []int{0x18, 0x1c} {
			for _, lo := range []int{4, 6, 20, 22} {
				f.field(o+equalizer, lo+1, lo, 1)
			}
		}
		f.set(o+0x40, 0x90)
		f.field(o+0x24, 31, 24, 0x40)
		f.field(o+0x80, 17, 16, 0)
		f.set(o, 1<<3) // power, and a moment later its filter
	}
	time.Sleep(50 * time.Microsecond)
	for half := range 2 {
		f.set(v.Connector*0x2000+half*0x1000, 1<<2)
	}
	s, id := v.lanes, 2*v.Connector
	o := id * 0x1000
	way := 0x1c + 4*v.Connector
	s.field(way, 0, 0, 0) // four lanes and a clock
	s.field(way, 10, 8, 2)
	if v.Connector == 0 {
		s.field(way, 13, 12, 2)
	}
	s.set(way, 1<<31)

	// SENINF
	s.field(0, 31, 31, 0)
	s.field(0, 11, 10, 3)
	s.field(o+0x824, 31, 24, 0xc9) // the order of the lanes
	s.put(o+0x614, 0x67)
	s.put(o+0x600, 0)
	s.put(o+0x604, 1<<16|1)
	s.set(o+0x200, 1)
	s.field(o+0x200, 30, 28, 0) // ten bits
	s.field(o+0x200, 14, 12, 0)
	s.field(o+0x204, 6, 5, 2) // from the lanes
	s.field(o+0x204, 1, 1, 0) // and not from its own pattern
	s.put(o+0xa0c, 1<<7)
	s.field(o+0xa08, 15, 8, 0x15) // how long a lane settles
	s.field(o+0xa00, 3, 0, 1<<v.Lanes-1)
	s.set(o+0xa00, 1<<25|1<<16|1<<4)
	s.field(o+0xa00, 27, 27, 0)
	s.field(o+0xa00, 7, 7, 0)
	s.field(o+0xa74, 11, 10, 0)
	s.field(o+0xa74, 2, 0, 3)
	s.field(o+0xae8, 10, 0, 0)
	s.put(o+0xb20, 0x1dff00)
	s.field(o+0xa40, 7, 0, 8)
	s.put(o+0xa20, 0xfffffffe)
	s.set(o+0x200, 1<<7)
	time.Sleep(10 * time.Microsecond)
	s.field(o+0x200, 7, 7, 0)

	// its first output, which CAMSV's first writer takes
	s.field(8, 3, 0, uint32(id))
	s.set(0xd00, 1<<31)
	s.field(0xd3c, 1, 0, 1)
	s.field(0xd3c, 4, 4, 0)
	s.field(0xd00, 15, 12, 8)
	s.field(0xd00, 8, 8, 0) // a point at a time
	s.field(0xd00, 21, 16, 0x1f)
	s.field(0xd00, 28, 22, 0x1b)
	s.field(0xd00, 29, 28, 2)
	s.field(0xd00, 10, 9, 0)
	s.set(0xd00, 1<<7)
	s.field(0xd00, 1, 0, 3)
	time.Sleep(10 * time.Microsecond)
	s.field(0xd00, 1, 0, 0)
	s.field(0x10, 11, 8, 0)
	s.put(0xd2c, 1<<13|0xc0000)
}

func (v *mtkCamera) start() error {
	for port := range uint32(15) { // every writer of the camera
		q := [3]uint32{3, 0x380 + 4*port, 1}
		if err := ask(v.receiver, translate, unsafe.Pointer(&q)); err != nil {
			return fmt.Errorf("the camera's memory cannot be guarded: %w", err)
		}
	}
	w, row, lines := v.writer, uint32(v.row()), uint32(v.Size[1])
	w.put(0x20, 4) // from anew
	w.put(0x20, 0)
	w.put(0x20, 1)
	for n := 0; w.get(0x20) != 3; n++ {
		if n > 50 {
			return errors.New("the camera's receiver does not start")
		}
		time.Sleep(100 * time.Microsecond)
	}
	w.put(0x20, 0)
	w.put(0x18, 0) // no interrupts: next looks at the count of pictures
	w.put(0x500, 0)
	w.put(0x508, uint32(v.Size[0])<<16)
	w.put(0x50c, lines<<16)
	w.put(0x510, 0x1000)
	w.put(0x10, 1|1<<2)
	w.put(0x14, 1)
	w.put(0x4c, 1) // ten bits, packed
	w.put(0x230, row-1)
	w.put(0x234, lines-1)
	w.put(0x238, 1<<19|3<<16|row)
	w.put(0x23c, 8<<28|0x80)
	w.put(0x240, 2<<8|2<<16)
	w.put(0x110, 0)
	w.put(0x220, v.addr[0])
	w.put(0x228, 0)
	v.now = 0
	w.put(0x500, 1)
	w.set(0x10, 1<<4)
	w.put(0x30, 1|1<<2|1<<15)
	w.put(0x504, 1)
	if v.Pattern {
		if err := v.tell(setPattern, 1); err != nil {
			return err
		}
	}
	return v.tell(setSending, 0) // last: a clock that never rests is only noticed when it starts
}

func (v *mtkCamera) stop() {
	_ = v.tell(setQuiet, 0)
	v.writer.put(0x504, 0)
	time.Sleep(50 * time.Millisecond) // it finishes the picture it is at
	v.writer.put(0x500, 0)
	v.writer.put(0x10, 0)
}

func (v *mtkCamera) count() uint8 { return uint8(v.writer.get(0x53c) >> 16) }

// next has the writer go on in the other half of the memory, and gives what is in this one. The new
// address counts from the beginning of a picture, and which one is not known: the second is sure.
func (v *mtkCamera) next() ([]byte, func() error, error) {
	was, done := v.count(), v.now
	v.now = 1 - v.now
	v.writer.put(0x220, v.addr[v.now])
	for t := time.Now(); v.count()-was < 2; time.Sleep(4 * time.Millisecond) {
		if time.Since(t) > 500*time.Millisecond { // none came: both halves are as they were
			return nil, nil, nil
		}
	}
	copy(v.raw, v.mem[done*len(v.mem)/2:])
	return v.raw, func() error { return nil }, nil
}

func (v *mtkCamera) expose(lines int, gain float64) {
	err := errors.Join(v.tell(setExposure, uint64(lines)), v.tell(setGain, uint64(gain*float64(v.Gain))))
	if err != nil {
		slog.Warn("The camera's exposure cannot be set", "err", err)
	}
}

func (v *mtkCamera) focus(to int) {
	if v.lens != nil {
		if err := v.lens.move(to); err != nil {
			slog.Warn("The camera's lens cannot be moved", "err", err)
		}
	}
}

func (v *mtkCamera) close() {
	if v.lens != nil {
		v.lens.close()
	}
	if v.front != nil {
		for half := range 2 {
			v.front.field(v.Connector*0x2000+half*0x1000, 3, 2, 0)
		}
	}
	if v.on {
		_ = v.tell(setClosed, 0)
		v.clock(0)
	}
	for _, m := range [][]byte{v.front, v.lanes, v.writer, v.mem} {
		if m != nil {
			_ = unix.Munmap(m)
		}
	}
	for _, fd := range []int{v.sensor, v.receiver, v.ion} {
		if fd >= 0 {
			_ = unix.Close(fd)
		}
	}
	oneCamera.Unlock()
}
