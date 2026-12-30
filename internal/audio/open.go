package audio

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"time"

	"github.com/hajimehoshi/go-mp3"
	"github.com/mewkiz/flac"

	"github.com/bruhautomation/openigor/internal/hw"
)

// Formats Home Assistant is asked for are plain WAV, at the speaker's own rate. MP3 and FLAC are for
// what comes from elsewhere.

var web = &http.Client{Transport: &http.Transport{ResponseHeaderTimeout: 20 * time.Second, MaxIdleConns: 2, IdleConnTimeout: 20 * time.Second}}

// Open begins to fetch a sound from an address.
func Open(ctx context.Context, url string) (Source, error) {
	ctx, stop := context.WithCancel(ctx)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		stop()
		return nil, err
	}
	req.Header.Set("User-Agent", "OpenIgor")
	resp, err := web.Do(req)
	if err != nil {
		stop()
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		stop()
		return nil, fmt.Errorf("the sound could not be fetched: %s", resp.Status)
	}
	s, err := Decode(resp.Body)
	if err != nil {
		resp.Body.Close()
		stop()
		return nil, err
	}
	return &closing{s, func() { stop(); resp.Body.Close() }}, nil
}

type closing struct {
	Source
	end func()
}

func (c *closing) Close() error { err := c.Source.Close(); c.end(); return err }

// Decode finds out what kind of sound it is.
func Decode(r io.Reader) (Source, error) {
	b := bufio.NewReaderSize(r, 64<<10)
	head, err := b.Peek(12)
	if err != nil {
		return nil, fmt.Errorf("no sound came: %w", err)
	}
	switch {
	case bytes.HasPrefix(head, []byte("RIFF")):
		return wav(b)
	case bytes.HasPrefix(head, []byte("fLaC")):
		f, err := flac.New(b)
		if err != nil {
			return nil, err
		}
		ch, down := int(f.Info.NChannels), int(f.Info.BitsPerSample)-16
		var left []float32
		return to48(int(f.Info.SampleRate), ch, func(p []float32) (int, error) {
			for len(left) == 0 {
				fr, err := f.ParseNext()
				if err != nil {
					return 0, err
				}
				k := float32(math.Pow(2, -float64(down)))
				left = make([]float32, 0, int(fr.BlockSize)*ch)
				for i := range int(fr.BlockSize) {
					for c := range ch {
						left = append(left, float32(fr.Subframes[c].Samples[i])*k)
					}
				}
			}
			n := copy(p, left)
			left = left[n:]
			return n, nil
		})
	case bytes.HasPrefix(head, []byte("ID3")) || head[0] == 0xff && head[1]&0xe0 == 0xe0:
		d, err := mp3.NewDecoder(b)
		if err != nil {
			return nil, err
		}
		return to48(d.SampleRate(), 2, s16(d))
	}
	return nil, errors.New("a kind of sound that cannot be played here")
}

// s16 reads little-endian samples.
func s16(r io.Reader) func([]float32) (int, error) {
	var buf []byte
	return func(p []float32) (int, error) {
		if cap(buf) < 2*len(p) {
			buf = make([]byte, 2*len(p))
		}
		n, err := io.ReadFull(r, buf[:2*len(p)])
		if err == io.ErrUnexpectedEOF {
			err = io.EOF
		}
		for i := range n / 2 {
			p[i] = float32(int16(binary.LittleEndian.Uint16(buf[2*i:])))
		}
		return n / 2, err
	}
}

func wav(r *bufio.Reader) (Source, error) {
	var h [12]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return nil, err
	}
	rate, ch, bits := 0, 0, 0
	for {
		var c [8]byte
		if _, err := io.ReadFull(r, c[:]); err != nil {
			return nil, err
		}
		size := int64(binary.LittleEndian.Uint32(c[4:]))
		switch string(c[:4]) {
		case "fmt ":
			b := make([]byte, min(size+size&1, 64))
			if _, err := io.ReadFull(r, b); err != nil || len(b) < 16 {
				return nil, errors.New("a WAV without its format")
			}
			ch, rate, bits = int(binary.LittleEndian.Uint16(b[2:])), int(binary.LittleEndian.Uint32(b[4:])), int(binary.LittleEndian.Uint16(b[14:]))
		case "data":
			if bits != 16 {
				return nil, fmt.Errorf("a WAV of %d bits", bits)
			}
			// While it is still being made its length is not known, and is written as 0 or as far too much.
			var body io.Reader = r
			if size > 0 && size < 0x7ffff000 {
				body = io.LimitReader(r, size)
			}
			return to48(rate, ch, s16(body))
		default:
			if _, err := io.CopyN(io.Discard, r, size+size&1); err != nil {
				return nil, err
			}
		}
	}
}

// Live is a voice as it comes in: 16 kHz, one channel, samples as large as an int16's.
func Live(read func([]float32) (int, error)) (Source, error) { return to48(hw.MicRate, 1, read) }

// changer makes any rate and number of channels the speaker's.
type changer struct {
	read   func([]float32) (int, error)
	ch     int
	step   float64
	at     float64
	in     []float32
	have   int // samples in in
	err    error
	direct bool
}

func to48(rate, ch int, read func([]float32) (int, error)) (Source, error) {
	if rate < 4000 || rate > 192000 || ch < 1 || ch > 8 {
		return nil, fmt.Errorf("sound at %d Hz with %d channels", rate, ch)
	}
	return &changer{read: read, ch: ch, step: float64(rate) / hw.Rate, in: make([]float32, 8192*ch), direct: rate == hw.Rate}, nil
}

func (c *changer) Close() error { return nil }

func (c *changer) Read(p []int16) (int, error) {
	n := 0
	for n+1 < len(p) {
		i := int(c.at)
		need := 2
		if c.direct {
			need = 1
		}
		if i+need > c.have/c.ch {
			// keep what is still needed, and read on
			keep := 0
			if i < c.have/c.ch {
				keep = copy(c.in, c.in[i*c.ch:c.have])
			}
			c.at -= float64(i)
			c.have = keep
			if c.err != nil {
				return n, c.err
			}
			k, err := c.read(c.in[keep : len(c.in)-c.ch])
			c.have += k
			c.err = err
			if k == 0 && err != nil {
				return n, err
			}
			continue
		}
		t := float32(c.at - float64(i))
		get := func(k int) float32 {
			a := c.in[i*c.ch+k]
			if need == 1 {
				return a
			}
			return a + (c.in[(i+1)*c.ch+k]-a)*t
		}
		l := get(0)
		r := l
		if c.ch > 1 {
			r = get(1)
		}
		p[n], p[n+1] = int16(max(min(l, 32767), -32768)), int16(max(min(r, 32767), -32768))
		n += 2
		c.at += c.step
	}
	return n, nil
}
