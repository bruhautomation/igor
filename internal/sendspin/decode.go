package sendspin

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/mewkiz/flac/frame"
	"github.com/pion/opus"

	"github.com/bruhautomation/openigor/internal/hw"
)

// format is one the server may send. The speaker takes 48 kHz stereo, so nothing else is offered.
type format struct {
	Codec      string `json:"codec"`
	Channels   int    `json:"channels"`
	SampleRate int    `json:"sample_rate"`
	BitDepth   int    `json:"bit_depth"`
}

// formats are in order of preference: without loss at half the size, small, and plain.
var formats = []format{{"flac", 2, hw.Rate, 16}, {"opus", 2, hw.Rate, 16}, {"pcm", 2, hw.Rate, 16}}

// decoder makes sound of one chunk; of a chunk that ends no frame it makes none.
type decoder func(data []byte) ([]int16, error)

func newDecoder(f format) (decoder, error) {
	if f.SampleRate != hw.Rate || f.Channels != 2 || f.BitDepth != 16 {
		return nil, fmt.Errorf("%s with %d Hz, %d channels and %d bits was not offered", f.Codec, f.SampleRate, f.Channels, f.BitDepth)
	}
	switch f.Codec {
	case "pcm":
		return func(b []byte) ([]int16, error) {
			s := make([]int16, len(b)/4*2)
			for i := range s {
				s[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
			}
			return s, nil
		}, nil
	case "opus":
		d, err := opus.NewDecoderWithOutput(hw.Rate, 2)
		if err != nil {
			return nil, err
		}
		return func(b []byte) ([]int16, error) {
			s := make([]int16, 5760*2) // the longest there is, 120 ms
			n, err := d.DecodeToInt16(b, s)
			if err != nil {
				return nil, err
			}
			return s[: n*2 : n*2], nil
		}, nil
	case "flac":
		return (&flacs{}).decode, nil
	}
	return nil, fmt.Errorf("there is no decoder for %q", f.Codec)
}

// flacs reads bare FLAC frames. A chunk is one or more of them, and one may go on in the next chunk.
type flacs struct{ part []byte }

func (d *flacs) decode(b []byte) (out []int16, err error) {
	defer func() { // the parser trusts what the frame says of itself
		if r := recover(); r != nil {
			d.part, err = nil, fmt.Errorf("a broken FLAC frame: %v", r)
		}
	}()
	if len(d.part) > 0 {
		b = append(d.part, b...)
	}
	d.part = nil
	for len(b) > 0 {
		r := bytes.NewReader(b)
		f, err := frame.Parse(r)
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			if len(b) > 1<<18 {
				return out, errors.New("a FLAC frame without an end")
			}
			d.part = bytes.Clone(b)
			return out, nil
		}
		if err != nil {
			return out, err
		}
		if len(f.Subframes) != 2 || f.BitsPerSample != 16 || f.SampleRate != 0 && f.SampleRate != hw.Rate {
			return out, fmt.Errorf("a FLAC frame with %d channels, %d bits and %d Hz", len(f.Subframes), f.BitsPerSample, f.SampleRate)
		}
		l, r2 := f.Subframes[0].Samples, f.Subframes[1].Samples
		for i := range min(len(l), len(r2)) {
			out = append(out, int16(l[i]), int16(r2[i]))
		}
		b = b[len(b)-r.Len():]
	}
	return out, nil
}
