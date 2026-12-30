package audio

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/third_party/aec"
)

func makeWAV(rate, ch int, secs float64, size uint32) []byte {
	var b bytes.Buffer
	n := int(float64(rate) * secs)
	b.WriteString("RIFF\xff\xff\xff\xffWAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(ch), uint32(rate), uint32(rate * ch * 2), uint16(ch * 2), uint16(16)} {
		_ = binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, size)
	for i := range n {
		for range ch {
			_ = binary.Write(&b, binary.LittleEndian, int16(10000*math.Sin(2*math.Pi*440*float64(i)/float64(rate))))
		}
	}
	return b.Bytes()
}

// Whatever comes, what goes out has the right length and pitch.
func TestDecode(t *testing.T) {
	for _, c := range []struct {
		rate, ch int
		size     uint32
	}{{48000, 2, 0}, {48000, 1, 0xffffffff}, {44100, 2, 44100 * 4}, {16000, 1, 16000 * 2}, {22050, 1, 0}} {
		s, err := Decode(bytes.NewReader(makeWAV(c.rate, c.ch, 1, c.size)))
		if err != nil {
			t.Fatal(err)
		}
		var all []int16
		p := make([]int16, 1920)
		for {
			n, err := s.Read(p)
			all = append(all, p[:n]...)
			if err == io.EOF {
				break
			} else if err != nil {
				t.Fatal(err)
			}
		}
		if n := len(all) / 2; n < 47900 || n > 48010 {
			t.Errorf("%+v: %d frames", c, n)
		}
		cross := 0
		for i := 2; i < len(all); i += 2 {
			if all[i-2] < 0 && all[i] >= 0 {
				cross++
			}
		}
		if cross < 437 || cross > 441 {
			t.Errorf("%+v: %d Hz", c, cross)
		}
	}
	if _, err := Decode(bytes.NewReader([]byte("<html>not a sound</html>"))); err == nil {
		t.Error("a web page was played")
	}
}

type tape struct {
	got  []int16
	at   time.Time
	pace time.Duration
}

func (s *tape) Write(b []int16) (time.Time, error) {
	if s.at.IsZero() {
		s.at = time.Now()
	}
	h := s.at.Add(80 * time.Millisecond)
	s.got = append(s.got, b...)
	s.at = s.at.Add(time.Second / 50)
	time.Sleep(time.Until(s.at))
	return h, nil
}
func (s *tape) Volume(float64) error { return nil }
func (s *tape) Close() error         { return nil }

func open(t *testing.T, secs float64) Source {
	s, err := Decode(bytes.NewReader(makeWAV(48000, 2, secs, 0)))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Music goes quiet under speech and comes back, and each ending is told once.
func TestMixer(t *testing.T) {
	out := &tape{}
	m := New(out)
	ends := make(chan string, 4)
	m.Music(open(t, 30), func(whole bool) { ends <- map[bool]string{true: "music ended", false: "music stopped"}[whole] })
	time.Sleep(300 * time.Millisecond)
	m.Speech(open(t, .4), func(whole bool) { ends <- map[bool]string{true: "speech ended", false: "speech stopped"}[whole] })
	if e := <-ends; e != "speech ended" {
		t.Fatal(e)
	}
	if !m.Sounding() {
		t.Error("nothing sounds")
	}
	m.StopMusic()
	if e := <-ends; e != "music stopped" {
		t.Fatal(e)
	}
	time.Sleep(900 * time.Millisecond)
	if m.Sounding() {
		t.Error("still sounding")
	}
}

// What the speaker played is taken out of what the microphone hears. The times are made up, so that
// it goes the same way each time: the canceller needs some seconds to learn a room.
func TestEcho(t *testing.T) {
	for _, off := range []int{0, 100, 170} { // where the microphone's pieces lie against the speaker's
		m := &Mixer{}
		f, _ := aec.NewFreq(2048, hw.MicRate)
		base, out := time.Now(), make([]int16, piece)
		ref, late := make([]int16, 320), make([]int16, 320)
		var all []int16
		x, y, played := uint32(1), 0., 0
		for n := range 400 {
			for ; played < n+8; played++ {
				for i := 0; i < len(out); i += 2 {
					x = x*1664525 + 1013904223
					y += (float64(int32(x))/float64(1<<31)*9000 - y) * .5
					out[i], out[i+1] = int16(y), int16(y)
				}
				m.remember(out, base.Add(time.Duration(played)*20*time.Millisecond), true)
			}
			end := base.Add(time.Duration(n+2)*20*time.Millisecond + time.Duration(off)*time.Second/hw.MicRate + 13*time.Microsecond)
			m.Played(ref, end)
			m.Played(late, end.Add(-9*time.Millisecond)) // the room's way from speaker to microphone
			all = append(all, ref...)
			if at := len(all) - 320 - 144; n > 2 && !slices.Equal(all[at:at+320], late) {
				t.Fatalf("offset %d, piece %d: what was played is not remembered where it was", off, n)
			}
			if _, err := f.Process(late, ref); err != nil {
				t.Fatal(err)
			}
		}
		if got := f.ERLE(); got < 14 {
			t.Errorf("offset %d: only %.1f dB of the echo went", off, got)
		}
	}
}
