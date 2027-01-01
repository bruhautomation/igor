// Package helper is the hardware contract over a local connection, for a device whose own system stays and
// does the hardware: Android, with the app in the folder android. It knows no device and no Android.
//
// The app listens, and lets in only programs of its own user. This side opens these connections, and the
// first line of each says what it is:
//
//	talk      one JSON object a line, both ways; the app begins with a hello
//	picture   five numbers for each frame, and a byte back when the next may come
//	speaker   20 ms of sound, and back when its first sample is heard
//	mic       when the last sample was heard, and 20 ms of sound, over and over
//	camera    which one in a line of JSON, then a byte for each picture wanted: its width, its height and its
//	          pixels come back, or no width, and the length of the reason and the reason. It is on while
//	          the line is open
//	video     a stream's address and a size in a line of JSON; its pictures come back, without a break
//
// Numbers outside of JSON are little-endian. A time is what the clock CLOCK_MONOTONIC shows, in nanoseconds:
// both sides read the same one.
package helper

import (
	"bufio"
	"cmp"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"

	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/lan"
)

// Version is that of what is said here. It goes up when an older app would not understand.
const Version = 1

// hello is what the app says first.
type hello struct {
	Hello   int      `json:"hello"` // its Version
	ID      string   `json:"id"`
	Maker   string   `json:"maker"`
	Model   string   `json:"model"`
	Short   string   `json:"short"`  // what people call it, if that is something else
	Screen  [2]int   `json:"screen"` // as large as it is drawn, the way the panel is made
	Edge    float64  `json:"edge"`   // its shorter side, in inches
	Has     []string `json:"has"`    // light, motion, battery, buzzer, mic, speaker, memory, announce, camera, behind, video
	Buttons []string `json:"buttons"`
}

// battery is what the app says of it.
type battery struct {
	Volts    float64 `json:"volts"`
	Percent  int     `json:"percent"`
	Celsius  float64 `json:"celsius"`
	Plugged  bool    `json:"plugged"`
	Charging bool    `json:"charging"`
	Care     string  `json:"care"`
}

// news is a line from the app. What is not in it has not changed.
type news struct {
	Touch   *[5]int64    `json:"touch"` // finger, phase, x, y, when
	Key     string       `json:"key"`
	Down    bool         `json:"down"`
	Light   *float64     `json:"light"`
	Pull    *[3]float64  `json:"pull"` // to the panel's right, to its top and out of its front, in g
	Battery *battery     `json:"battery"`
	Signal  *float64     `json:"signal"` // the Wi-Fi, in dBm; 0 is none
	Net     *lan.Net     `json:"net"`
	Muted   *bool        `json:"muted"`
	Senses  *[]hw.Sense  `json:"senses"`
	Facts   *[][2]string `json:"facts"`
}

// Link is the line to the app.
type Link struct {
	at   string
	talk net.Conn
	open lines
	mu   sync.Mutex // one line at a time
	gone chan struct{}

	touch chan hw.Touch
	keys  chan hw.Key

	light, signal atomic.Uint64 // float64s
	pull          atomic.Pointer[[3]float64]
	power         atomic.Pointer[battery]
	muted         atomic.Bool
	senses        atomic.Pointer[[]hw.Sense]
	facts         atomic.Pointer[[][2]string]
	there         struct { // the services the app says are here: their names by their types
		sync.Mutex
		all map[string]string
	}
}

// lines are the connections that are open.
type lines struct {
	sync.Mutex
	all  map[net.Conn]bool
	over bool
}

func (l *Link) dial(what string) (*net.UnixConn, error) {
	u, err := l.call()
	if err != nil {
		return nil, err
	}
	if _, err := io.WriteString(u, what+"\n"); err != nil {
		_ = l.drop(u)
		return nil, err
	}
	return u, nil
}

// call opens one more connection, unless the link is closed.
func (l *Link) call() (*net.UnixConn, error) {
	c, err := net.DialTimeout("unix", l.at, 5*time.Second)
	if err != nil {
		return nil, err
	}
	l.open.Lock()
	defer l.open.Unlock()
	if l.open.over {
		c.Close()
		return nil, net.ErrClosed
	}
	if l.open.all == nil {
		l.open.all = map[net.Conn]bool{}
	}
	l.open.all[c] = true
	return c.(*net.UnixConn), nil
}

// drop closes one connection.
func (l *Link) drop(c net.Conn) error {
	l.open.Lock()
	delete(l.open.all, c)
	l.open.Unlock()
	return c.Close()
}

// Close ends every connection to the app, for a program that begins anew without ending.
func (l *Link) Close() error {
	l.there.Lock()
	for kind, name := range l.there.all {
		_ = l.say("announce", service{Type: kind, Name: name})
	}
	l.there.all = nil
	l.there.Unlock()
	l.open.Lock()
	l.open.over = true
	l.open.Unlock()
	// What was said last gets lost if the line closes while there is something on it that was not read. So the
	// app hangs up first.
	if t, ok := l.talk.(*net.UnixConn); ok && t.CloseWrite() == nil {
		select {
		case <-l.gone:
		case <-time.After(500 * time.Millisecond):
		}
	}
	l.open.Lock()
	defer l.open.Unlock()
	for c := range l.open.all {
		_ = c.Close()
	}
	l.open.all = nil
	return nil
}

// Open asks the app at an address, "@name" or a path, what there is, and gives it as a device.
func Open(at string) (*hw.Device, error) {
	l := &Link{at: at, gone: make(chan struct{}), touch: make(chan hw.Touch, 256), keys: make(chan hw.Key, 16)}
	c, err := l.dial("talk")
	if err != nil {
		return nil, err
	}
	l.talk = c
	l.light.Store(math.Float64bits(math.NaN()))
	r := bufio.NewReaderSize(c, 64<<10)
	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	line, err := r.ReadBytes('\n')
	var h hello
	if err == nil {
		err = json.Unmarshal(line, &h)
	}
	if err == nil && h.Hello != Version {
		err = fmt.Errorf("the app speaks version %d and this program %d", h.Hello, Version)
	}
	if err != nil {
		_ = l.Close()
		return nil, err
	}
	_ = c.SetReadDeadline(time.Time{})
	has := func(w string) bool { return slices.Contains(h.Has, w) }
	d := &hw.Device{ID: h.ID, Maker: h.Maker, Model: h.Model, Short: cmp.Or(h.Short, h.Model), Host: l, Buttons: h.Buttons}
	if h.Screen[0] > 0 && h.Screen[1] > 0 {
		s, err := openPicture(l, h.Screen[0], h.Screen[1], has("memory"))
		if err != nil {
			_ = l.Close()
			return nil, err
		}
		d.Screen, d.Backlight, d.Touch, d.Edge = s, backlight{l}, l.touch, h.Edge
	}
	if len(h.Buttons) > 0 {
		d.Keys = l.keys
	}
	if has("speaker") {
		d.Speaker = &speaker{l: l}
	}
	if has("mic") {
		d.Mic, d.Shutter = &mic{l: l}, shutter{l}
	}
	if has("light") {
		d.Light = light{l}
	}
	if has("motion") {
		d.Motion = motion{l}
	}
	if has("battery") {
		d.Power = power{l}
	}
	if has("buzzer") {
		d.Buzzer = buzzer{l}
	}
	if has("camera") {
		d.Camera = &camera{l: l, which: "front"}
	}
	if has("behind") {
		c := &camera{l: l, which: "back"}
		if d.Behind = c; d.Camera == nil {
			d.Camera, d.Behind = c, nil
		}
	}
	if has("video") {
		d.Video = l.video
	}
	d.Signal = func() (float64, bool) {
		v := math.Float64frombits(l.signal.Load())
		return v, v < 0
	}
	d.Others = func() []hw.Sense {
		if s := l.senses.Load(); s != nil {
			return slices.Clone(*s)
		}
		return nil
	}
	if has("announce") {
		lan.Announce = l.announce
	}
	first := make(chan struct{})
	go l.listen(r, first)
	select { // it says how things stand right after the hello
	case <-first:
	case <-time.After(3 * time.Second):
	}
	return d, nil
}

// listen takes in what the app says. first is closed when it has said once how everything stands.
func (l *Link) listen(r *bufio.Reader, first chan struct{}) {
	defer close(l.gone)
	begun := false
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			l.open.Lock()
			over := l.open.over
			l.open.Unlock()
			if !over {
				slog.Error("The app is gone", "err", err)
			}
			return
		}
		var n news
		if err := json.Unmarshal(line, &n); err != nil {
			slog.Warn("The app said something that was not understood", "err", err)
			continue
		}
		l.take(n)
		if !begun {
			begun = true
			close(first)
		}
	}
}

func (l *Link) take(n news) {
	if t := n.Touch; t != nil && t[1] >= int64(hw.Down) && t[1] <= int64(hw.Lost) {
		f := hw.Touch{ID: int(t[0]), Phase: hw.Phase(t[1]), X: int(t[2]), Y: int(t[3]), At: when(t[4])}
		if f.Phase == hw.Move { // the next one says the same and more
			select {
			case l.touch <- f:
			default:
			}
		} else {
			select {
			case l.touch <- f:
			case <-time.After(time.Second):
			}
		}
	}
	if n.Key != "" {
		select {
		case l.keys <- hw.Key{Name: n.Key, Down: n.Down, At: time.Now()}:
		case <-time.After(time.Second):
		}
	}
	if n.Light != nil {
		l.light.Store(math.Float64bits(*n.Light))
	}
	if n.Pull != nil {
		l.pull.Store(n.Pull)
	}
	if n.Battery != nil {
		l.power.Store(n.Battery)
	}
	if n.Signal != nil {
		l.signal.Store(math.Float64bits(*n.Signal))
	}
	if n.Net != nil {
		lan.Tell(*n.Net)
	}
	if n.Muted != nil {
		l.muted.Store(*n.Muted)
	}
	if n.Senses != nil {
		l.senses.Store(n.Senses)
	}
	if n.Facts != nil {
		l.facts.Store(n.Facts)
	}
}

// say tells the app one thing.
func (l *Link) say(what string, v any) error {
	b, err := json.Marshal(map[string]any{what: v})
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_ = l.talk.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, err = l.talk.Write(append(b, '\n'))
	return err
}

// Ask passes on a setting that is the app's business.
func (l *Link) Ask(key string, value any) error {
	return l.say("ask", map[string]any{"key": key, "value": value})
}

// service is something the app is to say on the network, until it is told the same without a port.
type service struct {
	Type string   `json:"type"`
	Name string   `json:"name"`
	Port int      `json:"port"`
	Text []string `json:"text"`
}

func (l *Link) announce(kind, name string, port int, text []string) (io.Closer, error) {
	l.there.Lock()
	defer l.there.Unlock()
	if l.there.all == nil {
		l.there.all = map[string]string{}
	}
	l.there.all[kind] = name
	return silence{l, kind, name}, l.say("announce", service{kind, name, port, text})
}

type silence struct {
	l          *Link
	kind, name string
}

func (s silence) Close() error {
	s.l.there.Lock()
	defer s.l.there.Unlock()
	if s.l.there.all[s.kind] != s.name {
		return nil
	}
	delete(s.l.there.all, s.kind)
	return s.l.say("announce", service{Type: s.kind, Name: s.name})
}

// Facts are what the app has to say of itself, for people.
func (l *Link) Facts() [][2]string {
	if f := l.facts.Load(); f != nil {
		return slices.Clone(*f)
	}
	return nil
}

// Gone is closed when the app has ended.
func (l *Link) Gone() <-chan struct{} { return l.gone }

// clock is CLOCK_MONOTONIC now.
func clock() int64 {
	var t unix.Timespec
	if unix.ClockGettime(unix.CLOCK_MONOTONIC, &t) != nil {
		return 0
	}
	return t.Nano()
}

// when is a time on that clock as this program counts it. One that cannot be is now.
func when(at int64) time.Time {
	d := time.Duration(at - clock())
	if at == 0 || d < -5*time.Second || d > 5*time.Second {
		d = 0
	}
	return time.Now().Add(d)
}

type backlight struct{ l *Link }

func (b backlight) Set(level float64) error { return b.l.say("backlight", level) }

type buzzer struct{ l *Link }

func (b buzzer) Buzz(d time.Duration) { _ = b.l.say("buzz", max(d.Milliseconds(), 1)) }

// shutter is the app's own switch for the microphone: with it off, Android sees that nobody listens.
type shutter struct{ l *Link }

func (s shutter) Muted() (bool, error) { return s.l.muted.Load(), nil }
func (s shutter) Mute(on bool) error   { return s.l.say("mute", on) }

type light struct{ l *Link }

func (s light) Lux() (float64, error) {
	if v := math.Float64frombits(s.l.light.Load()); !math.IsNaN(v) {
		return v, nil
	}
	return 0, errors.New("the light has not been measured yet")
}

type motion struct{ l *Link }

func (m motion) Held() (hw.Turn, bool) {
	if p := m.l.pull.Load(); p != nil {
		return hw.Lies(p[0], p[1])
	}
	return 0, false
}

func (m motion) Facing() (float64, bool) {
	if p := m.l.pull.Load(); p != nil {
		return p[2], true
	}
	return 0, false
}

// power is only told how the battery is: no app may stop Android from charging, so it is no hw.Keeper.
type power struct{ l *Link }

func (p power) Battery() (hw.Battery, error) {
	b := p.l.power.Load()
	if b == nil {
		return hw.Battery{}, errors.New("nothing is known of the battery yet")
	}
	return hw.Battery{Volts: b.Volts, Percent: b.Percent, Celsius: b.Celsius, Plugged: b.Plugged, Charging: b.Charging, Care: b.Care}, nil
}

// speaker sends sound to the app, which gives back when it will be heard.
type speaker struct {
	l   *Link
	c   net.Conn
	buf []byte
	bad time.Time
	at  time.Time // while there is nobody to play it
}

func (s *speaker) Volume(v float64) error { return s.l.say("volume", v) }

func (s *speaker) Close() error {
	if s.c != nil {
		return s.l.drop(s.c)
	}
	return nil
}

func (s *speaker) Write(b []int16) (time.Time, error) {
	if s.c == nil && time.Since(s.bad) > time.Second {
		c, err := s.l.dial("speaker")
		if err != nil {
			s.bad = time.Now()
		} else {
			s.c = c
		}
	}
	if s.c != nil {
		at, err := s.send(b)
		if err == nil {
			return at, nil
		}
		slog.Warn("The app takes no sound", "err", err)
		_ = s.l.drop(s.c)
		s.c, s.bad = nil, time.Now()
	}
	// Everything else goes on at the same pace.
	if now := time.Now(); s.at.Before(now.Add(-time.Second)) {
		s.at = now
	}
	s.at = s.at.Add(time.Duration(len(b)/2) * time.Second / hw.Rate)
	time.Sleep(time.Until(s.at))
	return s.at, nil
}

func (s *speaker) send(b []int16) (time.Time, error) {
	s.buf = s.buf[:0]
	for _, v := range b {
		s.buf = binary.LittleEndian.AppendUint16(s.buf, uint16(v))
	}
	_ = s.c.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := s.c.Write(s.buf); err != nil {
		return time.Time{}, err
	}
	var at [8]byte
	if _, err := io.ReadFull(s.c, at[:]); err != nil {
		return time.Time{}, err
	}
	return when(int64(binary.LittleEndian.Uint64(at[:]))), nil
}

// step is how much sound the microphone gives at once, in samples.
const step = hw.MicRate / 50

type mic struct {
	l    *Link
	c    net.Conn
	left []int16   // of the last piece
	end  time.Time // when the last of those was heard
}

func (m *mic) Close() error {
	if m.c != nil {
		return m.l.drop(m.c)
	}
	return nil
}

func (m *mic) Read(b []int16) (time.Time, error) {
	for n := 0; ; {
		k := copy(b[n:], m.left)
		n, m.left = n+k, m.left[k:]
		if n == len(b) {
			return m.end.Add(-time.Duration(len(m.left)) * time.Second / hw.MicRate), nil
		}
		if err := m.more(); err != nil {
			if m.c != nil {
				_ = m.l.drop(m.c)
			}
			m.c, m.left = nil, nil
			return time.Time{}, err
		}
	}
}

func (m *mic) more() error {
	if m.c == nil {
		c, err := m.l.dial("mic")
		if err != nil {
			return err
		}
		m.c = c
	}
	var p [8 + 2*step]byte
	_ = m.c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.ReadFull(m.c, p[:]); err != nil {
		return err
	}
	m.end = when(int64(binary.LittleEndian.Uint64(p[:])))
	m.left = make([]int16, step)
	for i := range m.left {
		m.left[i] = int16(binary.LittleEndian.Uint16(p[8+2*i:]))
	}
	return nil
}
