package helper

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"io"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/lan"
)

// app is as much of the app as this package talks to.
type app struct {
	has    string
	said   chan map[string]any // what it was told
	talk   chan net.Conn
	frames chan frame
	sound  chan []byte
	asks   chan string // of its cameras and for video
}

type frame struct {
	w, h, turn, y0, y1 int
	pix                []byte // the whole canvas from shared memory, or the lines that came
	shared             bool
}

func (a *app) serve(t *testing.T) string {
	at := filepath.Join(t.TempDir(), "app")
	l, err := net.Listen("unix", at)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	a.said, a.talk, a.frames, a.sound = make(chan map[string]any, 20), make(chan net.Conn, 1), make(chan frame, 20), make(chan []byte, 20)
	a.asks = make(chan string, 20)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			t.Cleanup(func() { c.Close() })
			go a.answer(c.(*net.UnixConn))
		}
	}()
	return at
}

func (a *app) answer(c *net.UnixConn) {
	b, oob := make([]byte, 8), make([]byte, 64)
	what, fd := "", -1
	for !strings.HasSuffix(what, "\n") {
		n, m, _, _, err := c.ReadMsgUnix(b[:1], oob)
		if err != nil || n == 0 {
			return
		}
		what += string(b[:n])
		if ms, err := unix.ParseSocketControlMessage(oob[:m]); err == nil && len(ms) > 0 {
			if fds, err := unix.ParseUnixRights(&ms[0]); err == nil {
				fd = fds[0]
			}
		}
	}
	switch what {
	case "talk\n":
		_, _ = io.WriteString(c, `{"hello":1,"id":"android-x","maker":"Maker","model":"Tab","screen":[8,6],"has":["light","motion","battery","buzzer","mic","speaker"`+a.has+`],"buttons":["up","down"]}`+"\n")
		_, _ = io.WriteString(c, `{"light":42.5,"pull":[0,0.9,0.1],"battery":{"volts":4.1,"percent":77,"celsius":30,"plugged":true},"signal":-55,"net":{"links":[{"name":"wlan0","index":3,"ips":["192.0.2.7"]}],"names":["192.0.2.1"]},"facts":[["Android","16"]]}`+"\n")
		a.talk <- c
		for s := bufio.NewScanner(c); s.Scan(); {
			var m map[string]any
			_ = json.Unmarshal(s.Bytes(), &m)
			a.said <- m
		}
	case "picture\n", "lines\n":
		for {
			var n [20]byte
			if _, err := io.ReadFull(c, n[:]); err != nil {
				return
			}
			v := func(i int) int { return int(binary.LittleEndian.Uint32(n[4*i:])) }
			f := frame{v(0), v(1), v(2), v(3), v(4), nil, fd >= 0}
			if fd >= 0 {
				m, err := unix.Mmap(fd, 0, 4*8*6, unix.PROT_READ, unix.MAP_SHARED)
				if err != nil {
					return
				}
				f.pix = append(f.pix, m...)
				_ = unix.Munmap(m)
			} else {
				f.pix = make([]byte, 4*f.w*(f.y1-f.y0))
				if _, err := io.ReadFull(c, f.pix); err != nil {
					return
				}
			}
			a.frames <- f
			_, _ = c.Write([]byte{1})
		}
	case "speaker\n":
		for {
			b := make([]byte, 3840)
			if _, err := io.ReadFull(c, b); err != nil {
				return
			}
			a.sound <- b
			_, _ = c.Write(binary.LittleEndian.AppendUint64(nil, uint64(clock()+int64(100*time.Millisecond))))
		}
	case "camera\n", "video\n":
		r := bufio.NewReader(c)
		ask, _ := r.ReadString('\n')
		a.asks <- ask
		if what == "video\n" {
			for i := range 3 {
				_, _ = c.Write(bytes.Repeat([]byte{byte(i + 1)}, 4*4*2))
			}
			return
		}
		for i := byte(1); ; i++ {
			if _, err := r.ReadByte(); err != nil {
				a.asks <- "off"
				return
			}
			if i == 3 {
				_, _ = c.Write(append([]byte{0, 0, 0, 0, 3, 0, 0, 0}, "no!"...))
				continue
			}
			_, _ = c.Write(append([]byte{2, 0, 0, 0, 3, 0, 0, 0}, bytes.Repeat([]byte{i}, 4*2*3)...))
		}
	case "mic\n":
		for i := range 3 {
			b := binary.LittleEndian.AppendUint64(nil, uint64(clock()))
			for j := range step {
				b = binary.LittleEndian.AppendUint16(b, uint16(i*step+j))
			}
			_, _ = c.Write(b)
		}
	}
}

func soon[T any](t *testing.T, c <-chan T, what string) (v T) {
	t.Helper()
	select {
	case v = <-c:
	case <-time.After(5 * time.Second):
		t.Fatalf("no %s came", what)
	}
	return v
}

func open(t *testing.T, a *app) *hw.Device {
	t.Helper()
	d, err := Open(a.serve(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lan.Tell(lan.Net{}) })
	return d
}

func TestSenses(t *testing.T) {
	a := &app{}
	d := open(t, a)
	if d.ID != "android-x" || d.Maker != "Maker" || d.Model != "Tab" || len(d.Buttons) != 2 {
		t.Errorf("%+v", d)
	}
	if v, err := d.Light.Lux(); err != nil || v != 42.5 {
		t.Error("light", v, err)
	}
	if turn, ok := d.Motion.Held(); !ok || turn != 0 {
		t.Error("held", turn, ok)
	}
	if b, err := d.Power.Battery(); err != nil || b.Percent != 77 || !b.Plugged || b.Charging {
		t.Errorf("battery %+v %v", b, err)
	}
	if _, keeps := d.Power.(hw.Keeper); keeps {
		t.Error("it says that it can hold the charge")
	}
	if v, ok := d.Signal(); !ok || v != -55 {
		t.Error("signal", v, ok)
	}
	if ips := lan.Addresses(); len(ips) != 1 || ips[0] != "192.0.2.7" {
		t.Error("addresses", ips)
	}
	if f := d.Host.Facts(); len(f) != 1 || f[0] != [2]string{"Android", "16"} {
		t.Error("facts", f)
	}
	c := soon(t, a.talk, "line")
	_, _ = io.WriteString(c, "nonsense\n"+`{"touch":[1,0,5,4,0]}`+"\n"+`{"key":"up","down":true}`+"\n"+`{"muted":true}`+"\n"+`{"key":"up"}`+"\n")
	if f := soon(t, d.Touch, "touch"); f.ID != 1 || f.Phase != hw.Down || f.X != 5 || f.Y != 4 || time.Since(f.At) > time.Second {
		t.Errorf("%+v", f)
	}
	if k := soon(t, d.Keys, "key"); k.Name != "up" || !k.Down {
		t.Errorf("%+v", k)
	}
	if k := soon(t, d.Keys, "key"); k.Down {
		t.Errorf("%+v", k)
	}
	if m, _ := d.Shutter.Muted(); !m {
		t.Error("not muted")
	}
	for _, x := range []struct {
		do   func() error
		key  string
		want any
	}{{func() error { return d.Backlight.Set(0.5) }, "backlight", 0.5}, {func() error { return d.Shutter.Mute(true) }, "mute", true},
		{func() error { return d.Screen.Power(false) }, "screen", false}, {func() error { return d.Speaker.Volume(0.25) }, "volume", 0.25},
		{func() error { d.Buzzer.Buzz(12 * time.Millisecond); return nil }, "buzz", 12.0}} {
		if err := x.do(); err != nil {
			t.Error(x.key, err)
		}
		if m := soon(t, a.said, x.key); m[x.key] != x.want {
			t.Errorf("%s: %v", x.key, m)
		}
	}
	if err := d.Host.Ask("app.front", true); err != nil {
		t.Error(err)
	}
	if m, _ := soon(t, a.said, "ask")["ask"].(map[string]any); m["key"] != "app.front" || m["value"] != true {
		t.Error(m)
	}
	c.Close()
	soon(t, d.Host.Gone(), "end")
}

func TestPicture(t *testing.T) {
	for _, shared := range []bool{true, false} {
		a := &app{}
		if shared {
			a.has = `,"memory"`
		}
		d := open(t, a)
		c := image.NewRGBA(image.Rect(0, 0, 8, 6))
		put := func(x, y int, r uint8) { c.SetRGBA(x, y, color.RGBA{r, 0, 0, 255}) }
		put(7, 5, 9)
		soon(t, d.Screen.Ready(), "go-ahead")
		if err := d.Screen.Show(c, []image.Rectangle{image.Rect(0, 0, 1, 1)}, 0); err != nil {
			t.Fatal(err)
		}
		f := soon(t, a.frames, "frame")
		if f.shared != shared || f.w != 8 || f.h != 6 || f.y0 != 0 || f.y1 != 6 || f.pix[4*(5*8+7)] != 9 { // the first is all of it
			t.Errorf("%+v", f)
		}
		soon(t, d.Screen.Ready(), "go-ahead")
		put(2, 3, 5)
		if err := d.Screen.Show(c, []image.Rectangle{image.Rect(2, 3, 4, 4)}, 0); err != nil {
			t.Fatal(err)
		}
		f = soon(t, a.frames, "frame")
		at := 4 * 2
		if shared {
			at = 4 * (3*8 + 2)
		}
		if f.y0 != 3 || f.y1 != 4 || f.pix[at] != 5 {
			t.Errorf("%+v", f)
		}
		soon(t, d.Screen.Ready(), "go-ahead")
		tall := image.NewRGBA(image.Rect(0, 0, 6, 8)) // held the other way
		if err := d.Screen.Show(tall, nil, 1); err != nil {
			t.Fatal(err)
		}
		if f = soon(t, a.frames, "frame"); f.w != 6 || f.h != 8 || f.turn != 1 || f.y1 != 8 {
			t.Errorf("%+v", f)
		}
		if d.Screen.Show(image.NewRGBA(image.Rect(0, 0, 9, 9)), nil, 0) == nil {
			t.Error("a canvas of the wrong size was taken")
		}
	}
}

func TestSound(t *testing.T) {
	a := &app{}
	d := open(t, a)
	b := make([]int16, 1920)
	b[0], b[1919] = -2, 300
	at, err := d.Speaker.Write(b)
	if in := time.Until(at); err != nil || in < 0 || in > 100*time.Millisecond {
		t.Error("heard in", in, err)
	}
	if s := soon(t, a.sound, "sound"); s[0] != 0xfe || s[1] != 0xff || s[3838] != 300&0xff || s[3839] != 1 {
		t.Error("the sound came out otherwise")
	}
	m := make([]int16, 480) // a piece and a half
	first, err := d.Mic.Read(m)
	if err != nil || m[0] != 0 || m[479] != 479 {
		t.Fatal(m[0], m[479], err)
	}
	second, err := d.Mic.Read(m)
	if err != nil || m[0] != 480 || m[479] != 959 {
		t.Fatal(m[0], m[479], err)
	}
	if d := second.Sub(first); d < 0 || d > time.Second { // half a piece is still to come after the first
		t.Error(d)
	}
}

// An app that ends leaves the speaker's pace as it is, so that nothing runs away.
func TestGone(t *testing.T) {
	a := &app{}
	at := a.serve(t)
	l := &Link{at: at + "-not"}
	s := &speaker{l: l}
	began := time.Now()
	for range 5 {
		if _, err := s.Write(make([]int16, 1920)); err != nil {
			t.Fatal(err)
		}
	}
	if d := time.Since(began); d < 60*time.Millisecond || d > time.Second {
		t.Error("100 ms of sound took", d)
	}
}

// The app says on the network what it is asked to, until that is over; and a link that is closed leaves
// nothing open and opens nothing more.
func TestAnnounceAndClose(t *testing.T) {
	defer func() { lan.Announce = nil }()
	a := &app{has: `,"announce"`}
	d := open(t, a)
	if lan.Announce == nil {
		t.Fatal("the app offers it, and it is not used")
	}
	over, err := lan.Announce("_x._tcp", "me", 7, []string{"a=b"})
	if err != nil {
		t.Fatal(err)
	}
	if m, _ := soon(t, a.said, "announce")["announce"].(map[string]any); m["type"] != "_x._tcp" || m["name"] != "me" || m["port"] != 7. {
		t.Error(m)
	}
	_ = over.Close()
	if m, _ := soon(t, a.said, "silence")["announce"].(map[string]any); m["name"] != "me" || m["port"] != 0. {
		t.Error(m)
	}
	if _, err := d.Mic.Read(make([]int16, 160)); err != nil {
		t.Fatal(err)
	}
	if err := d.Host.Close(); err != nil {
		t.Error(err)
	}
	soon(t, d.Host.Gone(), "end")
	for range 2 {
		if _, err := d.Mic.Read(make([]int16, 640)); err == nil {
			t.Error("it still hears")
		}
	}
	if n := len(d.Host.(*Link).open.all); n != 0 {
		t.Errorf("%d connections are left", n)
	}
}
