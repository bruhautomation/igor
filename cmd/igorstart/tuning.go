package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
)

// The amplifier of the Echo Show 8 (a TI TAS5805M) has to be told how its speaker is built, or it could ruin it.
// The maker's kernel carries that as lists of register writes, one for each speaker there is, and its device tree
// says which one this unit has. Mainline's driver reads the same as a file of register and value pairs.
//
// Only lists that are known are taken, by their sums: a wrong one is worse than silence.
var tunings = map[string]uint32{ // sum: the speaker-config it is for
	"8c14a75c68e77d071cfc512f2fbeb002351eb2f26b0ee945bd94e87b10c45c49": 0,
	"5f3f4ddbcb081b6ac49a361c529ef99fcb010cee0100ae37088d831601ba9248": 1,
}

// Each list comes after the writes that wake the chip, which begin and end like this.
var (
	wakes = [][2]byte{{0x00, 0x00}, {0x7f, 0x00}, {0x03, 0x02}, {0xfe, 0x02}, {0x01, 0x11}}
	awake = [2]byte{0x02, 0x02}
)

const pause = 0xfe // not a register: wait

// tuning looks for the one of this unit. board is what its device tree says it is.
func tuning(path, board string) ([]byte, error) {
	m, err := read(path)
	if err != nil {
		return nil, err
	}
	if b := placed(m.kernel); b != nil {
		return b, nil
	}
	want, err := speaker(m.kernel, board)
	if err != nil {
		return nil, err
	}
	kernel, err := unpacked(m.kernel)
	if err != nil {
		return nil, err
	}
	for _, l := range lists(kernel) {
		// Some kernels have something behind the last list that looks like more of it.
		for cut := 0; cut <= 8 && len(l)-cut >= 100; cut++ {
			var b []byte
			for _, w := range l[:len(l)-cut] {
				if w[0] != pause {
					b = append(b, w[0], w[1])
				}
			}
			sum := sha256.Sum256(b)
			if is, ok := tunings[hex.EncodeToString(sum[:])]; ok && is == want {
				return b, nil
			}
		}
	}
	return nil, errors.New("this version of the maker's software has no tuning for the speaker that is known")
}

// placed finds a tuning that another system took from this unit and put behind its own kernel, with its length and
// its sum. It counts like the maker's, when it is one that is known.
func placed(kernel []byte) []byte {
	mark := []byte("T5DSPCF1")
	for from := 0; ; {
		i := bytes.Index(kernel[from:], mark)
		if i < 0 {
			return nil
		}
		from += i + len(mark)
		b := kernel[from:]
		if len(b) < 36 {
			return nil
		}
		n := binary.LittleEndian.Uint32(b)
		if n == 0 || n > 64<<10 || int(n) > len(b)-36 {
			continue
		}
		sum := sha256.Sum256(b[36 : 36+n])
		if _, ok := tunings[hex.EncodeToString(sum[:])]; ok && bytes.Equal(sum[:], b[4:36]) {
			return bytes.Clone(b[36 : 36+n])
		}
	}
}

func unpacked(kernel []byte) ([]byte, error) {
	if len(kernel) > 0x3c && string(kernel[0x38:0x3c]) == "ARMd" {
		return kernel, nil
	}
	at := bytes.Index(kernel, []byte{0x1f, 0x8b, 8})
	if at < 0 {
		return nil, errors.New("the kernel is packed in an unknown way")
	}
	z, err := gzip.NewReader(bytes.NewReader(kernel[at:]))
	if err != nil {
		return nil, err
	}
	z.Multistream(false)
	return io.ReadAll(io.LimitReader(z, 256<<20))
}

// lists finds the register writes: twelve bytes each, the register, the value and nothing.
func lists(kernel []byte) (out [][][2]byte) {
	write := func(at int) (w [2]byte, ok bool) {
		if at < 0 || at+12 > len(kernel) {
			return w, false
		}
		r, v := binary.LittleEndian.Uint32(kernel[at:]), binary.LittleEndian.Uint32(kernel[at+4:])
		return [2]byte{byte(r), byte(v)}, r < 256 && v < 256 && binary.LittleEndian.Uint32(kernel[at+8:]) == 0
	}
	var first []byte
	for _, w := range wakes {
		first = append(first, w[0], 0, 0, 0, w[1], 0, 0, 0, 0, 0, 0, 0)
	}
	for from := 0; ; {
		i := bytes.Index(kernel[from:], first)
		if i < 0 {
			return out
		}
		at := from + i
		for ok := true; ok; at += 12 {
			w, is := write(at)
			ok = is && w != awake
		}
		var l [][2]byte
		for ; ; at += 12 {
			w, ok := write(at)
			if !ok || bytes.HasPrefix(kernel[at:], first) {
				break
			}
			l = append(l, w)
		}
		out = append(out, l)
		from += i + len(first)
	}
}

// speaker reads which speaker the unit has from the device trees behind the kernel. There is one for each board
// the kernel is for; those for this board have to agree.
func speaker(kernel []byte, board string) (uint32, error) {
	var found []uint32
	for from := 0; ; {
		i := bytes.Index(kernel[from:], []byte{0xd0, 0x0d, 0xfe, 0xed})
		if i < 0 {
			break
		}
		if n := tree(kernel[from+i:], board); n != nil {
			found = append(found, n...)
		}
		from += i + 4
	}
	slices.Sort(found)
	found = slices.Compact(found)
	if len(found) != 1 {
		return 0, fmt.Errorf("the maker's software does not say which speaker this is (%d answers)", len(found))
	}
	return found[0], nil
}

// tree gives the speaker-config of every such amplifier that is in use, when the device tree is for the board.
func tree(b []byte, board string) (out []uint32) {
	u := func(at int) int {
		if at < 0 || at+4 > len(b) {
			return -1
		}
		return int(binary.BigEndian.Uint32(b[at:]))
	}
	total, at, names := u(4), u(8), u(12)
	if total < 40 || total > len(b) || at < 40 || names < 40 || at >= total || names >= total {
		return nil
	}
	b = b[:total]
	type node struct {
		amp, off bool
		config   []byte
	}
	var in []node
	for at+4 <= total {
		what := u(at)
		at += 4
		switch what {
		case 1: // a node begins, with its name
			n := bytes.IndexByte(b[at:], 0)
			if n < 0 {
				return nil
			}
			at += (n + 4) &^ 3
			in = append(in, node{})
		case 2:
			if len(in) == 0 {
				return nil
			}
			if n := in[len(in)-1]; n.amp && !n.off && len(n.config) == 4 {
				out = append(out, binary.BigEndian.Uint32(n.config))
			}
			in = in[:len(in)-1]
		case 3: // something it says
			size, name := u(at), names+u(at+4)
			at += 8
			if size < 0 || at+size > total || name >= total || len(in) == 0 {
				return nil
			}
			end := bytes.IndexByte(b[name:], 0)
			if end < 0 {
				return nil
			}
			n, value := &in[len(in)-1], b[at:at+size]
			switch string(b[name : name+end]) {
			case "compatible":
				if len(in) == 1 && !slices.ContainsFunc(bytes.Split(value, []byte{0}), func(s []byte) bool { return string(s) == board }) {
					return nil
				}
				n.amp = slices.ContainsFunc(bytes.Split(value, []byte{0}), func(s []byte) bool { return string(s) == "ti,tas5805m" })
			case "status":
				n.off = !bytes.HasPrefix(value, []byte("ok"))
			case "speaker-config":
				n.config = value
			}
			at += (size + 3) &^ 3
		case 4:
		default:
			return out
		}
	}
	return out
}

func writeTuning(image, board, out string) error {
	b, err := tuning(image, board)
	if err != nil {
		return err
	}
	return os.WriteFile(out, b, 0o600)
}
