package linux

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/bruhautomation/openigor/internal/hw"
)

// A camera whose sensor's raw picture comes through V4L2, as on a mainline kernel: the sensor, what
// receives it, and what writes it to memory are nodes of their own, found by their names. The sensor
// measures nothing itself, so exposure.go looks at the pictures and says how long the next ones take.

// Camera describes one.
type Camera struct {
	Mediatek  bool // on MediaTek's own kernel, mtkcam.go; what follows says where the sensor is there
	Place     int  // its number for the sensor
	Connector int  // of the chip
	Lanes     int  // that the sensor uses
	Pattern   bool // the sensor's own test pattern instead of what it sees
	Lens      Lens // the motor of its focus, if it has one

	Upright hw.Turn // the turn of the screen with which its pictures stand upright
	Turns   bool    // whether that is known
	Back    bool    // it looks away from whoever looks at the screen

	Sensor string   // how the sensor's name begins
	Chain  []string // how the names of what is behind it end; the last one has the pictures
	Size   [2]int   // of the raw picture
	First  string   // the colors of its first four points, two and two: bggr, rggb, gbrg or grbg
	Lines  int      // the longest a picture may take, in the sensor's lines
	Gain   int      // the sensor's number for a gain of 1
	Most   float64  // the most gain
	Black  int      // what the sensor says for black, of 1023
}

const (
	capture   = 9 // V4L2_BUF_TYPE_VIDEO_CAPTURE_MPLANE
	mapped    = 1 // V4L2_MEMORY_MMAP
	buffers   = 4
	exposure  = 0x00980911 // V4L2_CID_EXPOSURE
	analog    = 0x009e0903 // V4L2_CID_ANALOGUE_GAIN
	stays     = 8 * time.Second
	bufSize   = 88 // struct v4l2_buffer and v4l2_plane, for a processor of 64 bits
	planeSize = 64
)

// The two orders of colors, on the wire and in memory: ten bits a point, packed as MediaTek does.
var orders = map[string][2]uint32{"bggr": {0x3007, 0x41414270}, "rggb": {0x300f, 0x41415270}}

// Check finds what is wrong with a description.
func (c Camera) Check() error {
	if err := c.Lens.Check(); err != nil {
		return err
	}
	if c.Lens != (Lens{}) && !c.Mediatek {
		return errors.New("this driver moves no lens")
	}
	if c.Mediatek {
		if c.Place < 0 || c.Place > 7 || c.Connector < 0 || c.Connector > 2 || c.Lanes < 1 || c.Lanes > 4 {
			return errors.New("its place, connector or lanes make no sense")
		}
	} else if c.Pattern {
		return errors.New("this driver has no test pattern")
	} else if c.Sensor == "" || len(c.Chain) == 0 {
		return errors.New("the names of its parts are needed")
	}
	if c.Size[0] < 64 || c.Size[1] < 64 || c.Size[0]%4 != 0 || c.Size[1]%2 != 0 {
		return fmt.Errorf("its size %v is no use", c.Size)
	}
	if _, ok := orders[c.First]; !ok && !(c.Mediatek && (c.First == "gbrg" || c.First == "grbg")) {
		return fmt.Errorf("the order of its colors %q is not one this driver knows", c.First)
	}
	if c.Lines < 100 || c.Gain < 1 || c.Most < 1 || c.Black < 0 || c.Black > 512 {
		return errors.New("lines, gain, most_gain or black is missing or makes no sense")
	}
	return nil
}

var videos = "/sys/class/video4linux"

// Files are the nodes of its parts, the sensor first and the pictures last; nil when one is missing.
func (c Camera) Files() (out []string) {
	if c.Mediatek {
		out = []string{sensorDoor, receiveDoor, memoryDoor}
		if c.Lens.Path != "" {
			out = append(out, c.Lens.Path)
		}
		return out
	}
	all, _ := filepath.Glob(videos + "/*")
	find := func(is func(string) bool) (path, name string) {
		for _, d := range all {
			b, _ := os.ReadFile(d + "/name")
			if n := strings.TrimSpace(string(b)); is(n) {
				return "/dev/" + filepath.Base(d), n
			}
		}
		return "", ""
	}
	p, name := find(func(n string) bool { return strings.HasPrefix(n, c.Sensor+" ") })
	out = append(out, p)
	for _, end := range c.Chain {
		p, name = find(func(n string) bool { return strings.HasSuffix(n, end) })
		out = append(out, p)
	}
	p, _ = find(func(n string) bool { return name != "" && n == name+" video stream" })
	if out = append(out, p); slices.Contains(out, "") {
		return nil
	}
	return out
}

type camera struct {
	Camera
	mu     sync.Mutex
	asks   chan chan shot
	cancel context.CancelFunc
	done   chan struct{}
	focus  focuser // it stays between the times it is on
}

// Upright is how far its pictures have to be turned while the screen is held so.
func (c *camera) Upright(held hw.Turn) hw.Turn {
	if !c.Turns {
		return 0
	}
	if c.Back { // it sees the device turn the other way round
		return (c.Camera.Upright - held + 360) % 360
	}
	return (held - c.Camera.Upright + 360) % 360
}

type shot struct {
	m   *image.RGBA
	err error
}

// OpenCamera makes one. It stays off until a picture is wanted.
func OpenCamera(c Camera) hw.Camera { return &camera{Camera: c} }

func (c *camera) Picture(ctx context.Context) (*image.RGBA, error) {
	for {
		c.mu.Lock()
		if c.done == nil {
			run, cancel := context.WithCancel(context.Background())
			c.asks, c.cancel, c.done = make(chan chan shot), cancel, make(chan struct{})
			go c.run(run, c.asks, c.done)
		}
		asks, done := c.asks, c.done
		c.mu.Unlock()
		back := make(chan shot, 1)
		select {
		case asks <- back:
			select {
			case s := <-back:
				return s.m, s.err
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		case <-done: // it had just gone off
			c.gone(done)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (c *camera) gone(done chan struct{}) {
	c.mu.Lock()
	if c.done == done {
		c.done = nil
	}
	c.mu.Unlock()
}

func (c *camera) Stop() {
	c.mu.Lock()
	cancel, done := c.cancel, c.done
	c.mu.Unlock()
	if done != nil {
		cancel()
		<-done
		c.gone(done)
	}
}

func (c *camera) On() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.done == nil {
		return false
	}
	select {
	case <-c.done:
		return false
	default:
		return true
	}
}

// source is a camera that is open.
type source interface {
	start() error
	// next waits a little for a raw picture. It is good until back is called.
	next() (raw []byte, back func() error, err error)
	// expose says how long the next pictures take, and how much what comes is raised.
	expose(lines int, gain float64)
	// focus moves the lens. It has nothing to do without one.
	focus(to int)
	stop()
	close()
}

// run has the camera on for as long as pictures are asked for, and a little longer.
func (c *camera) run(ctx context.Context, asks chan chan shot, done chan struct{}) {
	defer close(done)
	var waits []chan shot
	tell := func(s shot) {
		for _, w := range waits {
			w <- s
		}
		waits = nil
	}
	v, err := c.open()
	if err == nil {
		defer v.close()
		err = v.start()
	}
	if err != nil {
		slog.Warn("The camera did not start", "err", err)
		t := time.NewTimer(2 * time.Second) // whoever asks in the meantime gets the same answer
		defer t.Stop()
		for {
			select {
			case w := <-asks:
				w <- shot{nil, err}
			case <-t.C:
				return
			case <-ctx.Done():
				return
			}
		}
	}
	defer v.stop()
	e := exposer{Camera: c.Camera, set: v.expose}
	e.begin()
	f, most := &c.focus, 3*time.Second // a dark room takes a while, and so does the lens
	if f.Camera, f.move = c.Camera, v.focus; c.Lens.Path != "" {
		f.begin()
		most = 6 * time.Second
	}
	began, wanted, came := time.Now(), time.Now(), time.Now()
	for n := 0; ctx.Err() == nil; {
		for more := true; more; {
			select {
			case w := <-asks:
				waits, wanted = append(waits, w), time.Now()
			default:
				more = false
			}
		}
		if len(waits) == 0 && time.Since(wanted) > stays {
			return
		}
		raw, back, err := v.next()
		if err != nil {
			tell(shot{nil, err})
			return
		}
		if raw == nil {
			if time.Since(came) > 3*time.Second {
				tell(shot{nil, errors.New("the camera sends no pictures")})
				return
			}
			continue
		}
		came = time.Now()
		n++
		calm := e.look(raw)
		if calm && c.Lens.Path != "" {
			calm = f.look(raw)
		}
		if len(waits) > 0 && (calm && n > 3 || n > 45 || n > 3 && time.Since(began) > most) {
			tell(shot{m: c.develop(raw)})
		}
		if err := back(); err != nil {
			tell(shot{nil, err})
			return
		}
	}
	tell(shot{nil, errors.New("the camera was turned off")})
}

// video is the open chain.
type video struct {
	Camera
	parts []*os.File
	maps  [][]byte
	buf   *[bufSize]byte
	plane *[planeSize]byte
}

func control(f *os.File, dir, nr uintptr, p unsafe.Pointer, size uintptr) error {
	for {
		_, _, e := unix.Syscall(unix.SYS_IOCTL, f.Fd(), dir<<30|size<<16|'V'<<8|nr, uintptr(p))
		if e == 0 {
			return nil
		}
		if e != unix.EINTR {
			return e
		}
	}
}

func (c Camera) open() (source, error) {
	if c.Mediatek {
		return c.openMediatek()
	}
	return c.openVideo()
}

func (c Camera) openVideo() (_ source, err error) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		return nil, errors.New("this driver is for a processor of 64 bits")
	}
	files := c.Files()
	if files == nil {
		return nil, errors.New("the camera did not answer when the device started. Turn the microphones on and restart the device")
	}
	v := &video{Camera: c, buf: new([bufSize]byte), plane: new([planeSize]byte)}
	defer func() {
		if err != nil {
			v.close()
		}
	}()
	for _, p := range files {
		f, err := os.OpenFile(p, os.O_RDWR, 0)
		if err != nil {
			return nil, err
		}
		v.parts = append(v.parts, f)
	}
	w, h, codes := uint32(c.Size[0]), uint32(c.Size[1]), orders[c.First]
	for i, f := range v.parts[:len(v.parts)-1] {
		q := [22]uint32{1, 0, w, h, codes[0], 1} // v4l2_subdev_format: in use, pad 0
		if err := control(f, 3, 5, unsafe.Pointer(&q), unsafe.Sizeof(q)); err != nil {
			return nil, fmt.Errorf("camera part %d: %w", i, err)
		}
		if q[2] != w || q[3] != h || q[4] != codes[0] {
			return nil, fmt.Errorf("camera part %d wants %dx%d in %#x", i, q[2], q[3], q[4])
		}
	}
	out := v.parts[len(v.parts)-1]
	q := new([52]uint32) // v4l2_format
	q[0], q[2], q[3], q[4], q[5] = capture, w, h, codes[1], 1
	if err := control(out, 3, 5, unsafe.Pointer(q), unsafe.Sizeof(*q)); err != nil {
		return nil, fmt.Errorf("the camera's pictures: %w", err)
	}
	if q[2] != w || q[3] != h || q[4] != codes[1] || int(q[8]) != c.row() {
		return nil, fmt.Errorf("the camera's pictures come as %dx%d in %#x, %d bytes a line", q[2], q[3], q[4], q[8])
	}
	ask := [5]uint32{buffers, capture, mapped, 0, 1} // 1: memory that is quick to read
	if err := control(out, 3, 8, unsafe.Pointer(&ask), unsafe.Sizeof(ask)); err != nil {
		return nil, fmt.Errorf("the camera's memory: %w", err)
	}
	for i := range ask[0] {
		v.pick(i)
		if err := control(out, 3, 9, unsafe.Pointer(v.buf), bufSize); err != nil {
			return nil, fmt.Errorf("the camera's memory: %w", err)
		}
		m, err := unix.Mmap(int(out.Fd()), int64(at32(v.plane[8:])), int(at32(v.plane[4:])), unix.PROT_READ, unix.MAP_SHARED)
		if err != nil {
			return nil, fmt.Errorf("the camera's memory: %w", err)
		}
		v.maps = append(v.maps, m)
		if err := v.give(); err != nil {
			return nil, err
		}
	}
	return v, nil
}

func (c Camera) row() int { return c.Size[0] / 4 * 5 }

func at32(b []byte) uint32 { return *(*uint32)(unsafe.Pointer(&b[0])) }

// pick makes buf speak of one buffer.
func (v *video) pick(i uint32) {
	*v.buf, *v.plane = [bufSize]byte{}, [planeSize]byte{}
	put := func(at int, n uint32) { *(*uint32)(unsafe.Pointer(&v.buf[at])) = n }
	put(0, i)
	put(4, capture)
	put(60, mapped)
	*(*unsafe.Pointer)(unsafe.Pointer(&v.buf[64])) = unsafe.Pointer(v.plane)
	put(72, 1)
}

func (v *video) out() *os.File { return v.parts[len(v.parts)-1] }

func (v *video) give() error {
	if err := control(v.out(), 3, 15, unsafe.Pointer(v.buf), bufSize); err != nil {
		return fmt.Errorf("the camera's memory: %w", err)
	}
	return nil
}

func (v *video) start() error {
	t := int32(capture)
	if err := control(v.out(), 1, 18, unsafe.Pointer(&t), 4); err != nil {
		return fmt.Errorf("the camera's sensor does not answer: %w", err)
	}
	return nil
}

func (v *video) focus(int) {}

func (v *video) stop() { t := int32(capture); _ = control(v.out(), 1, 19, unsafe.Pointer(&t), 4) }

func (v *video) next() (raw []byte, back func() error, err error) {
	p := []unix.PollFd{{Fd: int32(v.out().Fd()), Events: unix.POLLIN}}
	if n, err := unix.Poll(p, 200); n == 0 || errors.Is(err, unix.EINTR) {
		return nil, nil, nil
	} else if err != nil {
		return nil, nil, err
	}
	v.pick(0)
	if err := control(v.out(), 3, 17, unsafe.Pointer(v.buf), bufSize); errors.Is(err, unix.EAGAIN) {
		return nil, nil, nil
	} else if err != nil {
		return nil, nil, fmt.Errorf("the camera stopped: %w", err)
	}
	i, size := at32(v.buf[:]), v.row()*v.Size[1]
	if int(i) >= len(v.maps) || len(v.maps[i]) < size || int(at32(v.plane[:])) < size {
		return nil, nil, v.give() // half a picture
	}
	return v.maps[i][:size], func() error { v.pick(i); return v.give() }, nil
}

func (v *video) expose(lines int, gain float64) {
	for _, c := range [][2]uint32{{exposure, uint32(lines)}, {analog, uint32(gain * float64(v.Gain))}} {
		if err := control(v.parts[0], 3, 28, unsafe.Pointer(&c), 8); err != nil {
			slog.Warn("The camera's exposure cannot be set", "err", err)
		}
	}
}

func (v *video) close() {
	for _, m := range v.maps {
		_ = unix.Munmap(m)
	}
	v.maps = nil
	for _, f := range slices.Backward(v.parts) {
		_ = f.Close()
	}
	v.parts = nil
}
