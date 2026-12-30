package helper

import (
	"encoding/binary"
	"fmt"
	"image"
	"log/slog"
	"net"
	"os"
	"time"

	"golang.org/x/sys/unix"

	"github.com/bruhautomation/openigor/internal/hw"
)

// picture is the screen. The canvas lies in memory both sides see, upright and unturned: the app has a
// graphics chip to turn it with. Where the app says that this cannot be, because Android ends a program that
// asks for such memory before version 11, or where the kernel is too old for it, the lines that changed are
// sent along. They never go through a file: that would write to the device's flash all day.
type picture struct {
	l     *Link
	c     *net.UnixConn
	w, h  int
	mem   []byte // nil where the lines are sent
	ready chan bool
	was   [3]int // how the canvas was the last time: its size, and its turn
	buf   []byte
}

// plain, in the environment, has the lines sent even where memory could be shared, to test that.
const plain = "OPENIGOR_PLAIN_PICTURE"

func openPicture(l *Link, w, h int, share bool) (*picture, error) {
	if w*h > 8192*8192 {
		return nil, fmt.Errorf("a screen of %d by %d", w, h)
	}
	p := &picture{l: l, w: w, h: h, ready: make(chan bool, 1)}
	fd, err := -1, error(nil)
	if share && os.Getenv(plain) == "" {
		if fd, err = unix.MemfdCreate("picture", unix.MFD_CLOEXEC); err == nil {
			defer unix.Close(fd)
			if err = unix.Ftruncate(fd, int64(4*w*h)); err == nil {
				p.mem, err = unix.Mmap(fd, 0, 4*w*h, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
			}
		}
		if err != nil {
			slog.Info("This kernel shares no memory, so the picture is sent", "err", err)
			p.mem = nil
		}
	}
	c, err := net.DialTimeout("unix", l.at, 5*time.Second)
	if err != nil {
		return nil, err
	}
	p.c = c.(*net.UnixConn)
	if p.mem != nil {
		_, _, err = p.c.WriteMsgUnix([]byte("picture\n"), unix.UnixRights(fd), nil)
	} else {
		_, err = p.c.Write([]byte("lines\n"))
	}
	if err != nil {
		p.c.Close()
		return nil, err
	}
	go p.listen()
	p.ready <- true
	return p, nil
}

// listen is told by the app when it has taken the frame.
func (p *picture) listen() {
	b := make([]byte, 1)
	for {
		if _, err := p.c.Read(b); err != nil {
			return
		}
		select {
		case p.ready <- true:
		default:
		}
	}
}

func (p *picture) Size() (int, int)    { return p.w, p.h }
func (p *picture) Ready() <-chan bool  { return p.ready }
func (p *picture) Power(on bool) error { return p.l.say("screen", on) }
func (p *picture) Close() error        { return p.c.Close() }

func (p *picture) Show(c *image.RGBA, changed []image.Rectangle, t hw.Turn) error {
	w, h := c.Rect.Dx(), c.Rect.Dy()
	if w*h != p.w*p.h {
		return fmt.Errorf("a canvas of %d by %d for a screen of %d by %d", w, h, p.w, p.h)
	}
	if is := [3]int{w, h, int(t)}; is != p.was {
		p.was, changed = is, []image.Rectangle{c.Rect}
	}
	var all image.Rectangle
	for _, r := range changed {
		if r = r.Intersect(c.Rect); r.Empty() {
			continue
		}
		all = all.Union(r)
		if p.mem != nil {
			for y := r.Min.Y; y < r.Max.Y; y++ {
				copy(p.mem[4*(y*w+r.Min.X):4*(y*w+r.Max.X)], c.Pix[c.PixOffset(r.Min.X, y):])
			}
		}
	}
	p.buf = p.buf[:0]
	for _, v := range []int{w, h, int(t), all.Min.Y, all.Max.Y} {
		p.buf = binary.LittleEndian.AppendUint32(p.buf, uint32(v))
	}
	_ = p.c.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if _, err := p.c.Write(p.buf); err != nil {
		return err
	}
	if p.mem == nil {
		for y := all.Min.Y; y < all.Max.Y; {
			n := 1 // as many lines at once as lie together
			if c.Stride == 4*w {
				n = all.Max.Y - y
			}
			at := c.PixOffset(0, y)
			if _, err := p.c.Write(c.Pix[at : at+4*w*n]); err != nil {
				return err
			}
			y += n
		}
	}
	return nil
}
