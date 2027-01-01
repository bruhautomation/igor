package helper

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"net"
	"sync"
	"time"

	"github.com/bruhautomation/openigor/internal/hw"
)

// A camera stays on for a moment after a picture, as the next one may be wanted soon.
const lingers = 4 * time.Second

// most is how many pixels a picture can have.
const most = 16 << 20

// camera is one of the app's. It is on while its line is open.
type camera struct {
	l     *Link
	which string
	one   sync.Mutex // picture at a time

	mu   sync.Mutex
	c    net.Conn
	rest *time.Timer
}

func (k *camera) line() (net.Conn, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.rest != nil {
		k.rest.Stop()
	}
	if k.c != nil {
		return k.c, nil
	}
	c, err := k.l.dial("camera")
	if err != nil {
		return nil, err
	}
	b, _ := json.Marshal(map[string]string{"which": k.which})
	if _, err := c.Write(append(b, '\n')); err != nil {
		_ = k.l.drop(c)
		return nil, err
	}
	k.c = c
	return c, nil
}

// off closes a line, when it is still the one in use.
func (k *camera) off(c net.Conn) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if c != nil && k.c == c {
		_ = k.l.drop(c)
		k.c = nil
	}
}

func (k *camera) Picture(ctx context.Context) (*image.RGBA, error) {
	k.one.Lock()
	defer k.one.Unlock()
	c, err := k.line()
	if err != nil {
		return nil, err
	}
	defer context.AfterFunc(ctx, func() { k.off(c) })()
	m, err := shoot(c)
	if err != nil {
		k.off(c)
		if ctx.Err() != nil {
			err = errors.New("the camera took too long")
		}
		return nil, err
	}
	k.mu.Lock()
	k.rest = time.AfterFunc(lingers, func() { k.off(c) })
	k.mu.Unlock()
	return m, nil
}

func shoot(c net.Conn) (*image.RGBA, error) {
	if _, err := c.Write([]byte{1}); err != nil {
		return nil, err
	}
	var n [8]byte
	if _, err := io.ReadFull(c, n[:]); err != nil {
		return nil, err
	}
	w, h := int(binary.LittleEndian.Uint32(n[:])), int(binary.LittleEndian.Uint32(n[4:]))
	if w == 0 {
		why := make([]byte, min(h, 1000))
		if _, err := io.ReadFull(c, why); err != nil {
			return nil, err
		}
		return nil, errors.New(string(why))
	}
	if h == 0 || w > most || h > most || w*h > most {
		return nil, fmt.Errorf("the app gave a picture of %d by %d", w, h)
	}
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	_, err := io.ReadFull(c, m.Pix)
	return m, err
}

func (k *camera) On() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.c != nil
}

func (k *camera) Stop() {
	k.mu.Lock()
	c := k.c
	k.mu.Unlock()
	k.off(c)
}

// Upright is how far its pictures have to be turned: they come as they are right for a device that stands the
// way it was made.
func (k *camera) Upright(held hw.Turn) hw.Turn {
	if k.which == "back" { // it sees the device turn the other way round
		return (360 - held) % 360
	}
	return held
}

// film is a line with a stream's pictures.
type film struct {
	net.Conn
	l *Link
}

func (f film) Close() error { return f.l.drop(f.Conn) }

func (l *Link) video(_ context.Context, url string, w, h int) (net.Conn, error) {
	c, err := l.dial("video")
	if err != nil {
		return nil, err
	}
	b, _ := json.Marshal(map[string]any{"url": url, "w": w, "h": h})
	if _, err := c.Write(append(b, '\n')); err != nil {
		_ = l.drop(c)
		return nil, err
	}
	return film{c, l}, nil
}
