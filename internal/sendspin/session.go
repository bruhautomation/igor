package sendspin

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"github.com/bruhautomation/openigor/internal/hw"
)

// The server's clock is asked in bursts, and of each only the answer that was quickest counts.
const (
	syncEvery = 10 * time.Second
	burst     = 8
	syncWait  = 500 * time.Millisecond
)

const (
	ahead    = 30 * hw.Rate * 4 // bytes the server may send before they are due: 30 s
	decoded  = 3 * time.Second  // of that, this much is made into sound at a time
	silence  = 60 * time.Second // after which a connection is taken for dead
	audioMsg = 4                // the first byte of a message with sound
	header   = 1 + 8
)

var errHello = errors.New("the server did not answer the greeting")

// session is one connection.
type session struct {
	p     *Player
	ws    *websocket.Conn
	plain bool // from before encryption
	clock *clock

	heard   atomic.Int64 // when anything came last, in micros
	takes   atomic.Value // []string: what the server lets itself be asked
	level   chan struct{}
	answers chan [4]int64
	over    chan struct{}
	once    sync.Once
	wmu     sync.Mutex

	jobMu sync.Mutex
	more  sync.Cond
	jobs  []job
	size  int
	turn  int     // goes up when what waits is dropped
	dec   decoder // of the stream there is; nil when there is none
}

type job struct {
	dec  decoder
	at   int64
	data []byte
}

// end hangs up.
func (s *session) end() {
	s.once.Do(func() {
		close(s.over)
		s.jobMu.Lock()
		s.jobs = nil
		s.jobMu.Unlock()
		s.more.Broadcast()
	})
}

func (s *session) send(kind string, payload any) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	_ = s.ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return s.ws.WriteJSON(map[string]any{"type": kind, "payload": payload})
}

type message struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

func (s *session) run(ctx context.Context) error {
	p := s.p
	commands := []string{"volume", "mute"}
	if err := s.send("client/hello", map[string]any{
		"client_id": p.MAC, "name": p.Name(), "version": 1,
		"supported_roles": []string{"player@v1", "metadata@v1", "controller@v1"},
		"device_info":     map[string]string{"product_name": p.Model, "manufacturer": p.Maker, "software_version": p.Version},
		"player@v1_support": map[string]any{
			"supported_formats": formats, "buffer_capacity": ahead, "supported_commands": commands,
		},
	}); err != nil {
		return err
	}
	_ = s.ws.SetReadDeadline(time.Now().Add(10 * time.Second))
	var m message
	if err := s.ws.ReadJSON(&m); err != nil || m.Type != "server/hello" {
		return fmt.Errorf("%w: %q %v", errHello, m.Type, err)
	}
	slog.Info("Music Assistant is connected", "encrypted", !s.plain)
	p.change(func(is *State) { *is = State{Connected: true} })
	// Said at once, though the clock is not known yet: a server waits only some seconds for it.
	if err := s.state(); err != nil {
		return err
	}
	s.ws.SetPongHandler(func(string) error { return s.alive() })
	var all sync.WaitGroup
	defer all.Wait()
	defer s.end()
	all.Go(s.time)
	all.Go(s.work)
	all.Go(func() {
		ping := time.NewTicker(silence / 3)
		defer ping.Stop()
		for {
			select {
			case <-ping.C:
				_ = s.ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second))
			case <-s.level:
				_ = s.state()
			case <-ctx.Done():
				// Only after this word does Music Assistant come back by itself.
				_ = s.send("client/goodbye", map[string]string{"reason": "restart"})
				time.Sleep(200 * time.Millisecond)
				_ = s.ws.Close()
				return
			case <-s.over:
				_ = s.ws.Close()
				return
			}
		}
	})
	for {
		_ = s.alive()
		kind, b, err := s.ws.ReadMessage()
		if err != nil {
			if ctx.Err() != nil || websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
				return nil
			}
			return err
		}
		now := time.Now()
		if kind == websocket.BinaryMessage {
			if len(b) > header && b[0] == audioMsg {
				s.sound(int64(binary.BigEndian.Uint64(b[1:])), b[header:])
			}
			continue
		}
		var m message
		if err := json.Unmarshal(b, &m); err != nil {
			return err
		}
		if err := s.take(m, now); err != nil {
			slog.Warn("Music Assistant said what was not understood", "type", m.Type, "err", err)
		}
	}
}

func (s *session) alive() error {
	s.heard.Store(micros(time.Now()))
	return s.ws.SetReadDeadline(time.Now().Add(silence))
}

// state tells how the device is. Both volume and mute are said each time: a server takes what is missing
// for unchanged.
func (s *session) state() error {
	v, muted := s.p.Level()
	known := s.clock.known()
	pl := map[string]any{"volume": v, "muted": muted, "output_delay_ms": 0, "required_lead_time_ms": 300, "min_buffer_ms": 200}
	if s.plain {
		pl["static_delay_ms"] = 0
		pl["state"] = map[bool]string{true: "synchronized", false: "error"}[known]
	} else {
		pl["supported_commands"] = []string{"volume", "mute"}
	}
	return s.send("client/state", map[string]any{"available": known, "player": pl})
}

func about(roles []string) bool { return len(roles) == 0 || slices.Contains(roles, "player") }

// take acts on one message.
func (s *session) take(m message, now time.Time) error {
	p := s.p
	switch m.Type {
	case "server/time":
		var t struct {
			Sent     int64 `json:"client_transmitted"`
			Received int64 `json:"server_received"`
			Answered int64 `json:"server_transmitted"`
		}
		if err := json.Unmarshal(m.Payload, &t); err != nil {
			return err
		}
		select {
		case s.answers <- [4]int64{t.Sent, t.Received, t.Answered, micros(now)}:
		default:
		}
	case "stream/start":
		var v struct {
			Player *format `json:"player"`
		}
		if err := json.Unmarshal(m.Payload, &v); err != nil || v.Player == nil {
			return err
		}
		dec, err := newDecoder(*v.Player)
		if err != nil {
			return err
		}
		slog.Info("Music from Music Assistant", "codec", v.Player.Codec)
		s.jobMu.Lock()
		s.dec = dec
		s.jobMu.Unlock()
		p.open(s.clock)
		p.starts()
	case "stream/clear", "stream/end":
		var v struct {
			Roles []string `json:"roles"`
		}
		if err := json.Unmarshal(m.Payload, &v); err != nil || !about(v.Roles) {
			return err
		}
		s.jobMu.Lock()
		s.jobs, s.size, s.turn = nil, 0, s.turn+1
		if m.Type == "stream/end" {
			s.dec = nil
		}
		s.jobMu.Unlock()
		if m.Type == "stream/clear" {
			p.clear()
			break
		}
		p.close()
		p.stops()
	case "server/command":
		var v struct {
			Player *struct {
				Command string `json:"command"`
				Volume  int    `json:"volume"`
				Mute    bool   `json:"mute"`
			} `json:"player"`
		}
		if err := json.Unmarshal(m.Payload, &v); err != nil || v.Player == nil {
			return err
		}
		switch v.Player.Command {
		case "volume":
			p.Volume(min(max(v.Player.Volume, 0), 100))
		case "mute":
			p.Mute(v.Player.Mute)
		}
		return s.state()
	case "server/state":
		var v struct {
			Metadata   map[string]json.RawMessage `json:"metadata"`
			Controller *struct {
				Takes []string `json:"supported_commands"`
			} `json:"controller"`
		}
		if err := json.Unmarshal(m.Payload, &v); err != nil {
			return err
		}
		if v.Controller != nil {
			s.takes.Store(v.Controller.Takes)
		}
		if v.Metadata != nil {
			p.titled(v.Metadata)
		}
	}
	return nil
}

// titled shows what the title is. The server lets go of it as it stops, just before or after the sound ends;
// then it stays, to be shown as paused. Without a title for long, what plays has none.
func (p *Player) titled(m map[string]json.RawMessage) {
	p.change(func(is *State) {
		was := *is
		title := merge(is, m)
		if title {
			p.named++
		}
		if n := p.named; title && is.Title == "" && (was.Playing || was.Paused) {
			*is = was
			time.AfterFunc(2*between, func() {
				p.change(func(is *State) {
					if is.Playing && p.named == n {
						is.Title, is.Artist, is.Album = "", "", ""
					}
				})
			})
		}
	})
}

// merge takes what changed, and says whether that is the title: what is not mentioned stays, and null is
// nothing.
func merge(is *State, m map[string]json.RawMessage) bool {
	get := func(key string, to *string) bool {
		b, ok := m[key]
		if ok {
			var v string
			_ = json.Unmarshal(b, &v)
			*to = tidy(v)
		}
		return ok
	}
	was := is.Title
	title := get("title", &is.Title)
	artist, album := get("artist", &is.Artist), get("album", &is.Album)
	if title && is.Title != was && !artist && !album {
		// Music Assistant leaves out what a title does not have.
		is.Artist, is.Album = "", ""
	}
	return title
}

var tagged = regexp.MustCompile(`(?:^|[\s-])text="([^"]*)"`)

// tidy takes the title out of what some radio stations send in its place: text="…" song_spot="M" …
func tidy(s string) string {
	if strings.Contains(s, `song_spot="`) || strings.HasPrefix(s, `adContext="`) {
		if m := tagged.FindStringSubmatch(s); m != nil {
			return m[1]
		}
		return ""
	}
	return s
}

// sound puts a chunk where work takes it.
func (s *session) sound(at int64, data []byte) {
	s.jobMu.Lock()
	if s.dec != nil && s.size < 2*ahead {
		s.jobs = append(s.jobs, job{s.dec, at, data})
		s.size += len(data)
	}
	s.jobMu.Unlock()
	s.more.Signal()
}

// work decodes, not much ahead of what is heard: 30 s of sound take ten times the room decoded.
func (s *session) work() {
	bad := 0
	for {
		s.jobMu.Lock()
		for len(s.jobs) == 0 {
			select {
			case <-s.over:
				s.jobMu.Unlock()
				return
			default:
			}
			s.more.Wait()
		}
		j := s.jobs[0]
		s.jobs[0] = job{}
		s.jobs = s.jobs[1:]
		s.size -= len(j.data)
		turn := s.turn
		s.jobMu.Unlock()
		pcm, err := j.dec(j.data)
		if err != nil {
			if bad++; bad < 5 {
				slog.Warn("Music could not be decoded", "err", err)
			}
			continue
		}
		s.jobMu.Lock()
		if s.turn == turn { // or it was dropped meanwhile
			s.p.add(j.at, pcm)
		}
		s.jobMu.Unlock()
		for s.p.held() > decoded {
			select {
			case <-s.over:
				return
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
}

// time keeps the clock.
func (s *session) time() {
	t := time.NewTicker(syncEvery)
	defer t.Stop()
	for {
		s.ask()
		select {
		case <-s.over:
			return
		case <-t.C:
		}
	}
}

func (s *session) ask() {
	best, least := [4]int64{}, int64(math.MaxInt64)
	for range burst {
		sent := micros(time.Now())
		if s.send("client/time", map[string]int64{"client_transmitted": sent}) != nil {
			return
		}
		wait := time.After(syncWait)
		for got := false; !got; {
			select {
			case a := <-s.answers:
				if got = a[0] == sent; got {
					if way := (a[3] - a[0]) - (a[2] - a[1]); way < least {
						best, least = a, way
					}
				}
			case <-wait:
				got = true
			case <-s.over:
				return
			}
		}
	}
	if least == math.MaxInt64 {
		return
	}
	first := !s.clock.known()
	s.clock.round(best[0], best[1], best[2], best[3])
	if first {
		_ = s.state() // available from now on
	}
}
