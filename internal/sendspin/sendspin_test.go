package sendspin

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Sendspin/sendspin-go/pkg/protocol"
	"github.com/flynn/noise"
	"github.com/gorilla/websocket"
	"github.com/mewkiz/flac"
	"github.com/mewkiz/flac/frame"
	"github.com/mewkiz/flac/meta"

	"github.com/bruhautomation/openigor/internal/audio"
	"github.com/bruhautomation/openigor/internal/hw"
)

// serverNow is a server's clock, which has nothing to do with the device's.
var serverBase = time.Now()

func serverNow(t time.Time) int64 { return 7_000_000_123 + t.Sub(serverBase).Microseconds() }

// card is a pretend sound card whose clock is ppm too fast and whose word on when something is heard is off
// by up to a millisecond. It keeps what was played with the moment it was really heard.
type card struct {
	ppm   float64
	mu    sync.Mutex
	from  time.Time
	n     int
	got   []int16
	heard []time.Time // of each piece
}

func (c *card) at(n int) time.Time {
	return c.from.Add(time.Duration(float64(n) / hw.Rate / (1 + c.ppm/1e6) * 1e9))
}

func (c *card) Write(b []int16) (time.Time, error) {
	c.mu.Lock()
	if c.from.IsZero() || c.at(c.n).Before(time.Now()) { // it ran dry
		c.from, c.n = time.Now().Add(60*time.Millisecond), 0
	}
	h := c.at(c.n)
	c.got, c.heard = append(c.got, b...), append(c.heard, h)
	c.n += len(b) / 2
	c.mu.Unlock()
	time.Sleep(time.Until(h.Add(-60 * time.Millisecond)))
	return h.Add(time.Duration((rand.Float64()*2 - 1) * 1e6)), nil
}
func (c *card) Volume(float64) error { return nil }
func (c *card) Close() error         { return nil }

// Each sample of the test's music says which one it is.
func numbered(from, n int) []int16 {
	s := make([]int16, 0, 2*n)
	for i := from; i < from+n; i++ {
		s = append(s, int16(1+i%20000), int16(1+i/20000))
	}
	return s
}

// music is what a card played of it: for each sample heard, how many ms it was from its moment, and the
// samples that were not followed by the next.
func (c *card) music(start int64) (off []float64, jumps []int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	last := -1
	for p, h := range c.heard {
		for i := range hw.Piece {
			l, r := int(c.got[2*(p*hw.Piece+i)]), int(c.got[2*(p*hw.Piece+i)+1])
			if l == 0 || r == 0 {
				continue
			}
			k := l - 1 + (r-1)*20000
			is := float64(serverNow(h)) + float64(i)/hw.Rate*1e6
			off = append(off, (is-float64(start)-float64(k)/hw.Rate*1e6)/1000)
			if last >= 0 && k != last+1 {
				jumps = append(jumps, k-last-1)
			}
			last = k
		}
	}
	return off, jumps
}

// rig is a device with nothing but this in it.
type rig struct {
	*Player
	card  *card
	mix   *audio.Mixer
	addr  string
	mu    sync.Mutex
	vol   int
	muted bool
	told  []State
	stop  func()
}

func newRig(t *testing.T, ppm float64) *rig {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{addr: ln.Addr().String(), card: &card{ppm: ppm}, vol: 40}
	_ = ln.Close()
	r.mix = audio.New(r.card)
	r.Player = New(Options{Name: func() string { return "Test" }, Node: "test", MAC: "02:00:00:00:00:01", Addr: r.addr,
		Keys: filepath.Join(t.TempDir(), "keys.json"), Addresses: func() []string { return nil }, Wake: r.mix.Wake,
		Level: func() (int, bool) { r.mu.Lock(); defer r.mu.Unlock(); return r.vol, r.muted },
		Volume: func(v int) {
			r.mu.Lock()
			r.vol = v / 5 * 5
			r.mu.Unlock()
			r.Changed()
		},
		Mute: func(on bool) { r.mu.Lock(); r.muted = on; r.mu.Unlock(); r.Changed() },
		Tell: func(s State) { r.mu.Lock(); r.told = append(r.told, s); r.mu.Unlock() },
	})
	r.mix.Timed(r.Player)
	ctx, off := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { r.Run(ctx); close(done) }()
	r.stop = func() {
		off()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("it did not end")
		}
	}
	t.Cleanup(r.stop)
	return r
}

// maestro is the server's side of one connection, plain or encrypted.
type maestro struct {
	t      *testing.T
	ws     *websocket.Conn
	conn   *protocol.ServerConn // plain: the library's own
	mu     sync.Mutex
	tx, rx *noise.CipherState
	hello  map[string]any
	msgs   chan message
	states chan map[string]any
}

func dial(t *testing.T, r *rig) *websocket.Conn {
	t.Helper()
	for range 100 {
		ws, _, err := websocket.DefaultDialer.Dial("ws://"+r.addr+path, nil)
		if err == nil {
			t.Cleanup(func() { _ = ws.Close() })
			return ws
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("nobody answers")
	return nil
}

var raw = base64.RawURLEncoding

// connect greets the device. A plain one is turned away first, as a server without encryption is.
func connect(t *testing.T, r *rig, encrypted bool) *maestro {
	t.Helper()
	m := &maestro{t: t, msgs: make(chan message, 100), states: make(chan map[string]any, 100)}
	if !encrypted {
		ws := dial(t, r)
		if _, b, err := ws.ReadMessage(); err != nil || !bytes.Contains(b, []byte("client/init")) {
			t.Fatalf("first came %s %v", b, err)
		}
		_ = ws.Close()
		time.Sleep(100 * time.Millisecond)
		m.ws = dial(t, r)
	} else {
		m.ws = dial(t, r)
		m.shake()
	}
	go m.read()
	hello := protocol.ServerHello{ServerID: "s", Name: "Test server", Version: 1, ActiveRoles: []string{"player@v1", "metadata@v1", "controller@v1"}, ConnectionReason: "discovery"}
	if !encrypted {
		m.conn = protocol.NewServerConn(m.ws, "s", "Test server")
		t.Cleanup(m.conn.Close)
	} else {
		m.send("server/hello", hello)
	}
	h := m.wait("client/hello")
	if err := json.Unmarshal(h.Payload, &m.hello); err != nil {
		t.Fatal(err)
	}
	if !encrypted {
		m.send("server/hello", hello)
	} else {
		m.send("server/activate", map[string]any{"activities": []string{"playback"}, "active_roles": hello.ActiveRoles})
	}
	m.send("server/state", map[string]any{"controller": map[string]any{"supported_commands": []string{"play", "pause", "next", "previous"}}})
	return m
}

func (m *maestro) shake() {
	t := m.t
	_, first, err := m.ws.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}
	var e struct {
		Type    string
		Payload struct {
			ClientID string `json:"client_id"`
		}
	}
	if err := json.Unmarshal(first, &e); err != nil || e.Type != "client/init" {
		t.Fatalf("%s %v", first, err)
	}
	suite := noise.NewCipherSuite(noise.DH25519, noise.CipherChaChaPoly, noise.HashSHA256)
	me, _ := suite.GenerateKeypair(nil)
	peer, _ := raw.DecodeString(e.Payload.ClientID)
	mine := []byte(`{"type":"server/init","payload":{"server_id":"` + raw.EncodeToString(me.Public) + `","version":1}}`)
	_ = m.ws.WriteMessage(websocket.TextMessage, mine)
	psk := sha256.Sum256([]byte("sendspin-sentinel-psk-v1"))
	id := sha256.Sum256(append([]byte("sendspin-psk-id-v1"), psk[:]...))
	hs, err := noise.NewHandshakeState(noise.Config{CipherSuite: suite, Pattern: noise.HandshakeKK, Initiator: true, Prologue: append(slices.Clone(first), mine...),
		PresharedKey: psk[:], PresharedKeyPlacement: 2, StaticKeypair: me, PeerStatic: peer})
	if err != nil {
		t.Fatal(err)
	}
	b, _, _, err := hs.WriteMessage(nil, []byte(`{"psk_id":"`+raw.EncodeToString(id[:])+`","psk_category":"sn"}`))
	if err != nil {
		t.Fatal(err)
	}
	_ = m.ws.WriteJSON(map[string]any{"type": "noise/handshake", "payload": map[string]string{"data": raw.EncodeToString(b)}})
	var a struct{ Payload struct{ Data string } }
	if err := m.ws.ReadJSON(&a); err != nil {
		t.Fatal(err)
	}
	b, _ = raw.DecodeString(a.Payload.Data)
	if _, m.tx, m.rx, err = hs.ReadMessage(nil, b); err != nil {
		t.Fatalf("the handshake: %v", err)
	}
}

func (m *maestro) seal(b []byte) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, err := m.tx.Encrypt(nil, nil, b)
	if err == nil {
		err = m.ws.WriteMessage(websocket.BinaryMessage, c)
	}
	if err != nil {
		m.t.Log("sending:", err)
	}
}

func (m *maestro) send(kind string, v any) {
	if m.conn != nil {
		if err := m.conn.Send(kind, v); err != nil {
			m.t.Error(err)
		}
		return
	}
	b, _ := json.Marshal(protocol.Message{Type: kind, Payload: v})
	m.seal(append([]byte{0}, b...))
}

func (m *maestro) sound(at int64, b []byte) {
	c := protocol.CreateAudioChunk(at, b)
	if m.conn != nil {
		for m.conn.SendBinary(c) != nil {
			time.Sleep(time.Millisecond)
		}
		return
	}
	m.seal(slices.Insert(c, 9, 0, 0, 0, 0)) // how long before its moment it is sent, new with encryption
}

// read answers what is asked of the clock and passes on the rest.
func (m *maestro) read() {
	defer close(m.msgs)
	for {
		kind, b, err := m.ws.ReadMessage()
		if err != nil {
			return
		}
		now := time.Now()
		if m.rx != nil {
			if b, err = m.rx.Decrypt(nil, nil, b); err != nil || kind != websocket.BinaryMessage || b[0] != 0 {
				m.t.Errorf("not a message: %x %v", b[:min(len(b), 9)], err)
				return
			}
			b = b[1:]
		}
		var v message
		_ = json.Unmarshal(b, &v)
		switch v.Type {
		case "client/time":
			var q protocol.ClientTime
			_ = json.Unmarshal(v.Payload, &q)
			m.send("server/time", protocol.ServerTime{ClientTransmitted: q.ClientTransmitted, ServerReceived: serverNow(now), ServerTransmitted: serverNow(time.Now())})
		case "client/state":
			var s map[string]any
			_ = json.Unmarshal(v.Payload, &s)
			m.states <- s
		default:
			m.msgs <- v
		}
	}
}

func (m *maestro) wait(kind string) message {
	m.t.Helper()
	for end := time.After(5 * time.Second); ; {
		select {
		case v, ok := <-m.msgs:
			if !ok {
				m.t.Fatalf("hung up before %s", kind)
			}
			if v.Type == kind {
				return v
			}
		case <-end:
			m.t.Fatalf("no %s", kind)
		}
	}
}

// until waits for the device to say it is like this.
func (m *maestro) until(what string, f func(all, player map[string]any) bool) {
	m.t.Helper()
	for end := time.After(5 * time.Second); ; {
		select {
		case s := <-m.states:
			p, _ := s["player"].(map[string]any)
			if p["volume"] == nil || p["muted"] == nil {
				m.t.Fatalf("volume or mute is missing: %v", s)
			}
			if f(s, p) {
				return
			}
		case <-end:
			m.t.Fatalf("it never said that it is %s", what)
		}
	}
}

func (m *maestro) ready() {
	m.t.Helper()
	m.until("available", func(s, _ map[string]any) bool { return s["available"] == true })
}

func start(codec string) protocol.StreamStart {
	return protocol.StreamStart{Player: &protocol.StreamStartPlayer{Codec: codec, SampleRate: 48000, Channels: 2, BitDepth: 16}}
}

// flacFrames is the music from there on as bare frames of n samples.
func flacFrames(t *testing.T, from, n, count int) [][]byte {
	var b bytes.Buffer
	enc, err := flac.NewEncoder(&b, &meta.StreamInfo{BlockSizeMin: uint16(n), BlockSizeMax: uint16(n), SampleRate: 48000, NChannels: 2, BitsPerSample: 16})
	if err != nil {
		t.Fatal(err)
	}
	b.Reset()
	var out [][]byte
	for k := range count {
		s := numbered(from+k*n, n)
		f := &frame.Frame{Header: frame.Header{HasFixedBlockSize: true, BlockSize: uint16(n), SampleRate: 48000, Channels: frame.ChannelsLR, BitsPerSample: 16, Num: uint64(k)}}
		for ch := range 2 {
			sub := &frame.Subframe{SubHeader: frame.SubHeader{Pred: frame.PredVerbatim}, NSamples: n}
			for i := range n {
				sub.Samples = append(sub.Samples, int32(s[2*i+ch]))
			}
			f.Subframes = append(f.Subframes, sub)
		}
		if err := enc.WriteFrame(f); err != nil {
			t.Fatal(err)
		}
		out = append(out, bytes.Clone(b.Bytes()))
		b.Reset()
	}
	return out
}

func bytesOf(s []int16) []byte {
	b := make([]byte, 0, 2*len(s))
	for _, v := range s {
		b = binary.LittleEndian.AppendUint16(b, uint16(v))
	}
	return b
}

func check(t *testing.T, r *rig, begin int64, secs float64, most float64) {
	t.Helper()
	off, jumps := r.card.music(begin)
	if len(off) == 0 {
		t.Fatal("nothing was heard")
	}
	worst := 0.
	for _, v := range off {
		worst = max(worst, math.Abs(v))
	}
	t.Logf("%.2f s heard, %.2f ms off at the start, %.2f at the end, %.2f at most, %d samples put in or left out", float64(len(off))/hw.Rate, off[0], off[len(off)-1], worst, len(jumps))
	if got := float64(len(off)) / hw.Rate; got < secs-.05 || got > secs+.05 {
		t.Errorf("%.2f s were heard, not %.2f", got, secs)
	}
	if math.Abs(off[0]) > 2 || worst > most {
		t.Errorf("%.2f ms off at the start and %.2f at most", off[0], worst)
	}
	for _, j := range jumps {
		if j != 1 && j != -1 {
			t.Errorf("a jump of %d samples", j)
		}
	}
}

// The music is heard at its moment and whole, with every codec, both kinds of connection, and sound cards
// that run too fast or too slow.
func TestInStep(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		codec     string
		encrypted bool
		ppm       float64
	}{{"pcm", false, 0}, {"pcm", true, 500}, {"flac", true, -500}, {"flac", false, 300}} {
		t.Run(fmt.Sprintf("%s encrypted=%v %+.0f", c.codec, c.encrypted, c.ppm), func(t *testing.T) {
			t.Parallel()
			r := newRig(t, c.ppm)
			m := connect(t, r, c.encrypted)
			m.ready()
			const secs, n = 12, 1200
			var frames [][]byte
			if c.codec == "flac" {
				frames = flacFrames(t, 0, n, secs*48000/n) // takes a while: before the moment is set
			}
			begin := serverNow(time.Now()) + 500_000
			m.send("stream/start", start(c.codec))
			for k := range secs * 48000 / n {
				b := bytesOf(numbered(k*n, n))
				if frames != nil {
					b = frames[k]
				}
				m.sound(begin+int64(k)*n*1e6/48000, b)
			}
			time.Sleep((secs + 1) * time.Second)
			check(t, r, begin, secs, 3.5)
		})
	}
}

// A skip begins the next title at its own moment, what is late is left out, and what is asked for by the
// device's own setting comes that much later.
func TestSkipLateDelay(t *testing.T) {
	t.Parallel()
	r := newRig(t, 0)
	m := connect(t, r, true)
	m.ready()
	pcm := func(begin int64, from, n int) {
		for k := from; k < from+n; k += 960 {
			m.sound(begin+int64(k)*1e6/48000, bytesOf(numbered(k, 960)))
		}
	}
	m.send("server/state", map[string]any{"metadata": map[string]any{"title": "One", "artist": "Somebody"}})
	m.send("stream/start", start("pcm"))
	one := serverNow(time.Now()) + 400_000
	pcm(one, 0, 48000*5)
	time.Sleep(1400 * time.Millisecond)
	m.send("stream/end", map[string]any{"roles": []string{"artwork"}}) // not the sound's
	time.Sleep(200 * time.Millisecond)
	m.send("stream/end", protocol.StreamEnd{})
	time.Sleep(300 * time.Millisecond) // what the card has already
	first, jumps := r.card.music(one)
	if s := float64(len(first)) / hw.Rate; s < 1 || s > 1.6 || len(jumps) > 0 {
		t.Errorf("%.2f s of the first title, %d jumps", s, len(jumps))
	}
	r.card.mu.Lock()
	r.card.got, r.card.heard = nil, nil
	r.card.mu.Unlock()

	m.send("server/state", map[string]any{"metadata": map[string]any{"title": "Two"}})
	m.send("stream/start", start("pcm"))
	r.Delay(100 * time.Millisecond)
	two := serverNow(time.Now()) - 300_000 // it has begun elsewhere
	pcm(two, 0, 48000*2)
	time.Sleep(2300 * time.Millisecond)
	off, jumps := r.card.music(two)
	if len(off) == 0 {
		t.Fatal("the second title was not heard")
	}
	if off[0] < 98 || off[0] > 102 || len(jumps) > 0 || len(off) > 48000*2-9600 {
		t.Errorf("second title: %.2f ms after its moment, %d samples, jumps %v", off[0], len(off), jumps)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, s := range r.told[2:] {
		if !s.Playing {
			t.Errorf("%d: it was shown as ended between two titles: %+v", i, r.told)
		}
	}
	if s := r.told[len(r.told)-1]; s.Title != "Two" || s.Artist != "" {
		t.Errorf("%+v", s)
	}
}

// Volume and mute go both ways, and play, pause and stop reach the server.
func TestCommands(t *testing.T) {
	t.Parallel()
	for _, encrypted := range []bool{false, true} {
		t.Run(fmt.Sprint("encrypted=", encrypted), func(t *testing.T) {
			t.Parallel()
			r := newRig(t, 0)
			m := connect(t, r, encrypted)
			if s, _ := m.hello["player@v1_support"].(map[string]any); s == nil || len(s["supported_formats"].([]any)) != 3 {
				t.Errorf("%v", m.hello)
			}
			if _, has := m.hello["client_id"]; has == encrypted {
				t.Errorf("the id: %v", m.hello)
			}
			m.until("not ready", func(s, p map[string]any) bool { return s["available"] == false && p["volume"] == 40. })
			m.ready()
			m.send("server/command", map[string]any{"player": map[string]any{"command": "volume", "volume": 62}})
			m.until("at 60", func(_, p map[string]any) bool { return p["volume"] == 60. })
			m.send("server/command", map[string]any{"player": map[string]any{"command": "volume", "volume": 0}})
			m.until("at 0", func(_, p map[string]any) bool { return p["volume"] == 0. })
			m.send("server/command", map[string]any{"player": map[string]any{"command": "mute", "mute": true}})
			m.until("mute", func(_, p map[string]any) bool { return p["muted"] == true })
			r.Mute(false)
			m.until("not mute", func(_, p map[string]any) bool { return p["muted"] == false })

			if r.Do("pause") {
				t.Error("a pause was asked for with nothing playing")
			}
			asked := func(want string) {
				t.Helper()
				var v struct{ Controller struct{ Command string } }
				_ = json.Unmarshal(m.wait("client/command").Payload, &v)
				if v.Controller.Command != want {
					t.Errorf("asked for %q, not %q", v.Controller.Command, want)
				}
			}
			m.send("server/state", map[string]any{"metadata": map[string]any{"title": "One", "artist": "Somebody", "album": nil}})
			m.send("stream/start", start("pcm"))
			is := func(what string, f func(s State) bool) {
				t.Helper()
				for range 300 {
					if f(r.State()) {
						return
					}
					time.Sleep(10 * time.Millisecond)
				}
				t.Errorf("not %s: %+v", what, r.State())
			}
			is("playing", func(s State) bool { return s.Playing && s.Title == "One" && s.Artist == "Somebody" })
			if !r.Do("next") || !r.Do("pause") {
				t.Error("it was not asked")
			}
			asked("next")
			asked("pause")
			is("paused", func(s State) bool { return s.Paused && !s.Playing })
			// This is all that Music Assistant does then.
			m.send("server/state", map[string]any{"metadata": map[string]any{"title": nil, "artist": nil}})
			m.send("stream/end", protocol.StreamEnd{})
			time.Sleep(100 * time.Millisecond)
			is("paused with its title", func(s State) bool { return s.Paused && s.Title == "One" })
			r.Do("play")
			asked("play")
			m.send("stream/start", start("pcm"))
			is("playing again", func(s State) bool { return s.Playing && !s.Paused })
			// A stop from there looks the same, and comes back as a pause.
			m.send("stream/end", protocol.StreamEnd{})
			time.Sleep(100 * time.Millisecond)
			if s := r.State(); !s.Playing {
				t.Errorf("shown as ended at once: %+v", s)
			}
			is("paused from there", func(s State) bool { return s.Paused && s.Title == "One" })
			m.send("stream/start", start("pcm"))
			is("playing", func(s State) bool { return s.Playing })
			if !r.Do("stop") {
				t.Error("no stop")
			}
			asked("pause") // the server takes no stop
			is("stopped", func(s State) bool { return !s.Playing && !s.Paused && s.Connected })
		})
	}
}

// After a lost connection the server comes again and is taken; a second one at the same time is not. When
// the device ends it says so.
func TestAgain(t *testing.T) {
	t.Parallel()
	r := newRig(t, 0)
	m := connect(t, r, true)
	m.ready()
	m.send("stream/start", start("pcm"))
	time.Sleep(100 * time.Millisecond)
	if _, resp, err := websocket.DefaultDialer.Dial("ws://"+r.addr+path, nil); err == nil || resp == nil || resp.StatusCode != 409 {
		t.Errorf("a second server: %v", err)
	}
	_ = m.ws.NetConn().Close() // without a word
	time.Sleep(300 * time.Millisecond)
	if s := r.State(); s != (State{}) {
		t.Errorf("still shown: %+v", s)
	}
	m = connect(t, r, true)
	m.ready()
	begin := serverNow(time.Now()) + 400_000
	m.send("stream/start", start("pcm"))
	for k := range 50 {
		m.sound(begin+int64(k)*20_000, bytesOf(numbered(k*960, 960)))
	}
	time.Sleep(1700 * time.Millisecond)
	check(t, r, begin, 1, 2.5)
	go r.stop()
	var bye protocol.ClientGoodbye
	if _ = json.Unmarshal(m.wait("client/goodbye").Payload, &bye); bye.Reason != "restart" {
		t.Errorf("%+v", bye)
	}
}

// A server that has spoken encrypted is not spoken to in the open because it hung up once.
func TestNoDowngrade(t *testing.T) {
	t.Parallel()
	r := newRig(t, 0)
	m := connect(t, r, true)
	m.ready()
	_ = m.ws.Close()
	time.Sleep(200 * time.Millisecond)
	for range 2 {
		ws := dial(t, r)
		if _, b, err := ws.ReadMessage(); err != nil || !bytes.Contains(b, []byte("client/init")) {
			t.Fatalf("%s %v", b, err)
		}
		_ = ws.Close()
		time.Sleep(200 * time.Millisecond)
	}
}

// FLAC frames may come cut in two or two at once, and nonsense is an error, not the end.
func TestFLAC(t *testing.T) {
	t.Parallel()
	f := flacFrames(t, 0, 1152, 4)
	d, err := newDecoder(formats[0])
	if err != nil {
		t.Fatal(err)
	}
	var got []int16
	all := slices.Concat(f...)
	for _, cut := range [][2]int{{0, 100}, {100, len(f[0])}, {len(f[0]), len(f[0]) + len(f[1]) + len(f[2])}, {len(f[0]) + len(f[1]) + len(f[2]), len(all)}} {
		s, err := d(all[cut[0]:cut[1]])
		if err != nil {
			t.Fatal(cut, err)
		}
		got = append(got, s...)
	}
	if !slices.Equal(got, numbered(0, 4*1152)) {
		t.Errorf("%d samples, not what went in", len(got)/2)
	}
	for i := range 2000 {
		b := bytes.Clone(f[0])
		for range 1 + i%5 {
			b[rand.IntN(len(b))] ^= byte(1 + rand.IntN(255))
		}
		_, err := (&flacs{}).decode(b[:rand.IntN(len(b)+1)])
		if err == io.EOF {
			t.Fatal("EOF")
		}
	}
	for _, f := range []format{{"flac", 2, 44100, 16}, {"pcm", 2, 48000, 24}, {"pcm", 1, 48000, 16}, {"mp3", 2, 48000, 16}} {
		if _, err := newDecoder(f); err == nil {
			t.Errorf("%+v was taken", f)
		}
	}
}

func TestTitles(t *testing.T) {
	is := State{Title: "One", Artist: "Somebody", Album: "First"}
	for _, c := range []struct {
		m    string
		want State
	}{
		{`{"progress":{}}`, is},
		{`{"album":null}`, State{Title: "One", Artist: "Somebody"}},
		{`{"title":"Two"}`, State{Title: "Two"}},
		{`{"title":"Two","artist":"Other"}`, State{Title: "Two", Artist: "Other", Album: "First"}},
		{`{"title":"text=\"Static\" song_spot=\"M\" MediaBaseId=\"1\""}`, State{Title: "Static"}},
		{`{"title":"adContext=\"x\""}`, State{}},
	} {
		v := is
		var m map[string]json.RawMessage
		_ = json.Unmarshal([]byte(c.m), &m)
		if merge(&v, m); v != c.want {
			t.Errorf("%s: %+v", c.m, v)
		}
	}
}
