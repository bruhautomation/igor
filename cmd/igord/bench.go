package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"image"
	"io"
	"net/http"
	"net/http/pprof"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/bruhautomation/igor/internal/hw"
	"github.com/bruhautomation/igor/internal/paint"
	"github.com/bruhautomation/igor/internal/ui"
)

// bench is for whoever works on the device: fingers from afar, and how it does. The web page lets in
// only what comes with the device's own key.
func (g *igor) bench() http.Handler {
	mux := http.NewServeMux()
	// drag=x0,y0,x1,y1,ms in the picture's pixels; the same place twice is a tap. What such a finger moves
	// stays on the glass: a test that swipes over an alarm must not turn it off. real=1 lets it through.
	mux.HandleFunc("POST /bench/touch", func(w http.ResponseWriter, r *http.Request) {
		if g.shell == nil {
			http.NotFound(w, r)
			return
		}
		var v []int
		for _, s := range strings.Split(r.URL.Query().Get("drag"), ",") {
			n, err := strconv.Atoi(s)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			v = append(v, n)
		}
		if len(v) != 5 || v[4] > 10000 {
			http.Error(w, "x0,y0,x1,y1,ms", http.StatusBadRequest)
			return
		}
		g.dry.Store(time.Now().Add(time.Minute).UnixNano()) // some keys count down before they do a thing
		if r.URL.Query().Get("real") == "1" {
			g.dry.Store(0)
		}
		g.shell.Finger(hw.Touch{ID: 9, Phase: hw.Down, X: v[0], Y: v[1], At: time.Now()})
		n := max(v[4]/12, 1)
		for i := 1; i <= n; i++ {
			time.Sleep(12 * time.Millisecond)
			g.shell.Finger(hw.Touch{ID: 9, Phase: hw.Move, X: v[0] + (v[2]-v[0])*i/n, Y: v[1] + (v[3]-v[1])*i/n, At: time.Now()})
		}
		g.shell.Finger(hw.Touch{ID: 9, Phase: hw.Up, X: v[2], Y: v[3], At: time.Now()})
	})
	mux.HandleFunc("POST /bench/act", func(_ http.ResponseWriter, r *http.Request) { g.act(r.URL.Query().Get("what")) })
	mux.HandleFunc("POST /bench/do", func(w http.ResponseWriter, r *http.Request) {
		switch q := r.URL.Query(); q.Get("what") {
		case "talk":
			g.ears.Talk()
		case "ring":
			g.ring("Test")
		case "quiet":
			g.quiet()
		case "saver":
			g.post((*ui.Shell).Saver)
		case "wake":
			g.post((*ui.Shell).Wake)
		case "everyone", "call", "accept", "end":
			g.call(q.Get("what"), q.Get("who"))
		case "splash":
			g.post((*ui.Shell).Splash)
		case "play":
			go g.play(q.Get("url"))
		case "announce":
			go g.announce(q.Get("url"))
		default:
			g.command(q.Get("what"))
		}
	})
	mux.HandleFunc("GET /bench/health", func(w http.ResponseWriter, _ *http.Request) {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		out := map[string]any{"version": Version, "up_s": int(time.Since(g.began).Seconds()), "goroutines": runtime.NumGoroutine(), "heap_mb": m.HeapAlloc >> 20, "from_system_mb": m.Sys >> 20, "photos": g.album.Count(), "house": g.house.Sat.Subscribed(), "signed_in": g.line.Base() != "", "call": g.kin.Call.State().Phase.String(), "call_loudness": g.kin.Call.Loudness()}
		if b, err := os.ReadFile("/proc/self/stat"); err == nil {
			if f := strings.Fields(string(b)); len(f) > 15 {
				u, _ := strconv.Atoi(f[13])
				s, _ := strconv.Atoi(f[14])
				out["cpu_s"] = float64(u+s) / 100
			}
		}
		if g.ears != nil {
			out["listening_share"], out["echo_db"], out["words"] = g.ears.Health()
			out["mic_level"] = g.ears.Level()
			out["microphones"], out["focus"] = g.ears.Together()
			out["voice"] = g.ears.State()
		}
		g.mu.Lock()
		out["timers"], out["ringing"] = len(g.timers), g.ringing.Load()
		g.mu.Unlock()
		if g.shell != nil {
			out["screen"] = g.shell.Pace()
		}
		if g.dev.Light != nil {
			out["lux"], _ = g.dev.Light.Lux()
		}
		if g.dev.Motion != nil {
			t, ok := g.dev.Motion.Held()
			out["held"] = []any{t, ok}
		}
		if g.dev.Power != nil {
			out["battery"], _ = g.dev.Power.Battery()
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
	// The body is a WAV file, or bare samples: 16 bits, 16000 a second, one channel.
	mux.HandleFunc("POST /bench/hear", func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 40<<20)) // twenty minutes
		if err != nil || g.ears == nil {
			http.Error(w, "too long, or there is no microphone", http.StatusBadRequest)
			return
		}
		if len(b) > 44 && string(b[:4]) == "RIFF" {
			if binary.LittleEndian.Uint32(b[24:]) != hw.MicRate || binary.LittleEndian.Uint16(b[22:]) != 1 || binary.LittleEndian.Uint16(b[34:]) != 16 {
				http.Error(w, "16 bits, 16000 a second, one channel", http.StatusBadRequest)
				return
			}
			if i := bytes.Index(b, []byte("data")); i > 0 && len(b) >= i+8 {
				b = b[i+8:]
			}
		}
		s := make([]int16, len(b)/2)
		for i := range s {
			s[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
		}
		g.ears.Feed(s)
	})
	mux.HandleFunc("GET /bench/profile", pprof.Profile)
	mux.Handle("GET /bench/heap", pprof.Handler("heap"))
	return mux
}

// pretend is a device with nothing behind it, to work on the screens with.
func pretend(size string) *hw.Device {
	d := &hw.Device{ID: "pretend", Maker: "Igor", Model: "pretend device", Short: "Pretend", Speaker: &dumb{}, Mic: deaf{}}
	if n, ok := strings.CutPrefix(size, "ring"); ok { // a speaker with so many lights and no screen
		k, _ := strconv.Atoi(n)
		d.Ring, d.Model, d.Buttons = dark(max(k, 1)), "pretend speaker", []string{"volume-up", "volume-down", "action"}
		return d
	}
	size, sees := strings.CutSuffix(size, "+camera")
	if sees {
		d.Camera = &still{}
	}
	a, b, _ := strings.Cut(size, "x")
	w, _ := strconv.Atoi(a)
	h, _ := strconv.Atoi(b)
	d.Screen, d.Light, d.Motion, d.Buzzer, d.Power = glass{w, h}, calm{}, calm{}, calm{}, calm{}
	d.Buttons = []string{"power", "volume-up", "volume-down"}
	d.Near = func() (float64, bool) { return 26, true }
	d.Others = func() []hw.Sense {
		return []hw.Sense{{ID: "heat.cpu", Name: "Processor", Value: 41, Unit: "°C", Say: "41 °C"}, {ID: "heat.supply", Name: "Power supply", Value: 36, Unit: "°C", Say: "36 °C"}}
	}
	return d
}

// still is a pretend camera, which sees a wall in the evening sun.
type still struct{ on atomic.Bool }

func (s *still) Picture(context.Context) (*image.RGBA, error) {
	s.on.Store(true)
	c := paint.New(1056, 784)
	c.Fade(c.Rect, paint.Ink{R: 226, G: 188, B: 150, A: 255}, paint.Ink{R: 120, G: 86, B: 80, A: 255})
	c.Round(560, 120, 300, 380, 6, paint.Ink{R: 255, G: 226, B: 176, A: 90})
	c.Round(0, 640, 1056, 144, 0, paint.Ink{R: 84, G: 60, B: 56, A: 255})
	return c.RGBA, nil
}
func (s *still) On() bool { return s.on.Load() }
func (s *still) Stop()    { s.on.Store(false) }

// calm is what else a pretend tablet has: an evenly lit room, a full enough battery, nothing that moves.
type calm struct{}

func (calm) Lux() (float64, error)   { return 200, nil }
func (calm) Held() (hw.Turn, bool)   { return 0, true }
func (calm) Facing() (float64, bool) { return .2, true }
func (calm) Buzz(time.Duration)      {}
func (calm) Hold(bool) error         { return nil }
func (calm) Rests() bool             { return true }
func (calm) Battery() (hw.Battery, error) {
	return hw.Battery{Volts: 3.9, Percent: 76, Celsius: 26, Plugged: true}, nil
}

type dark int

func (d dark) Count() int         { return int(d) }
func (dark) Set([][3]uint8) error { return nil }

type dumb struct{ at time.Time }

func (*dumb) Volume(float64) error { return nil }
func (*dumb) Close() error         { return nil }
func (d *dumb) Write(b []int16) (time.Time, error) {
	if now := time.Now(); d.at.Before(now.Add(-time.Second)) {
		d.at = now
	}
	d.at = d.at.Add(time.Duration(len(b)/2) * time.Second / hw.Rate)
	time.Sleep(time.Until(d.at))
	return d.at, nil
}

type deaf struct{}

func (deaf) Close() error { return nil }
func (deaf) Read(b []int16) (time.Time, error) {
	clear(b)
	time.Sleep(time.Duration(len(b)) * time.Second / hw.MicRate)
	return time.Now(), nil
}

type glass struct{ w, h int }

func (g glass) Size() (int, int)                                   { return g.w, g.h }
func (g glass) Show(*image.RGBA, []image.Rectangle, hw.Turn) error { return nil }
func (g glass) Power(bool) error                                   { return nil }
func (g glass) Close() error                                       { return nil }
func (g glass) Ready() <-chan bool {
	c := make(chan bool, 1)
	time.AfterFunc(16*time.Millisecond, func() { c <- true })
	return c
}
