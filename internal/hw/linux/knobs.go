package linux

import (
	"encoding/binary"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
	"unsafe"
)

// Knob is a setting for one of a sound chip's controls. Value is a number, a word from the control's
// own list, or a list of bytes.
type Knob struct {
	Name     string `yaml:"name"`
	Value    any    `yaml:"value"`
	From     string `yaml:"from"`        // a file with the bytes, for what is each unit's own or its maker's
	Wait     int    `yaml:"wait_ms"`     // before it
	Twice    bool   `yaml:"twice"`       // the other way first: some chips are only told of a change
	Optional bool   `yaml:"if_there_is"` // not every kernel has it
}

// Check finds a value that no control takes.
func (k Knob) Check() error {
	if k.From != "" {
		if k.Value != nil {
			return fmt.Errorf("%q: a value and a file to take it from", k.Name)
		}
		k.Value = 0
	}
	switch v := k.Value.(type) {
	case int, bool, string:
	case []any:
		if len(v) == 0 || len(v) > 512 {
			return fmt.Errorf("%q: %d bytes", k.Name, len(v))
		}
		for _, x := range v {
			if n, ok := x.(int); !ok || n < 0 || n > 255 {
				return fmt.Errorf("%q: %v is not a byte", k.Name, x)
			}
		}
	default:
		return fmt.Errorf("%q: a value is a number, a word or bytes, not %v", k.Name, k.Value)
	}
	if k.Name == "" || len(k.Name) > 43 {
		return fmt.Errorf("%q is not a control's name", k.Name)
	}
	return nil
}

// turn sets controls in their order. One that fails is said and passed over.
func turn(card string, knobs []Knob) {
	f, err := os.OpenFile(card, os.O_RDWR, 0)
	if err != nil {
		slog.Warn("The sound card's controls did not open", "err", err)
		return
	}
	defer f.Close()
	for _, k := range knobs {
		time.Sleep(time.Duration(k.Wait) * time.Millisecond)
		if err := k.turn(f); err != nil && !k.Optional {
			slog.Warn("Setting up the sound chip", "err", err)
		}
	}
}

// element is struct snd_ctl_elem_value or _info with a control's name in it.
func element(name string, size int) []byte {
	b := make([]byte, size)
	binary.LittleEndian.PutUint32(b[4:], 2) // the mixer
	copy(b[16:59], name)
	return b
}

// bytesIn reads numbers from 0 to 255 with spaces between them.
func bytesIn(file string) ([]any, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var out []any
	for _, w := range strings.Fields(string(b)) {
		n, err := strconv.ParseUint(w, 10, 8)
		if err != nil {
			return nil, err
		}
		out = append(out, int(n))
	}
	if len(out) == 0 || len(out) > 512 {
		return nil, fmt.Errorf("%d bytes in %s", len(out), file)
	}
	return out, nil
}

func (k Knob) turn(f *os.File) error {
	if k.From != "" {
		v, err := bytesIn(k.From)
		if err != nil {
			return fmt.Errorf("%q: %w", k.Name, err)
		}
		k.Value = v
	}
	b := element(k.Name, elemSize) // id (64 bytes), a flag, 128 numbers, reserved
	at := b[72:]
	set := func() error {
		if err := ctl(f, iowr('U', 0x13, uintptr(len(b))), unsafe.Pointer(&b[0])); err != nil {
			return fmt.Errorf("%q: %w", k.Name, err)
		}
		return nil
	}
	n := 0
	switch v := k.Value.(type) {
	case bool:
		if v {
			n = 1
		}
	case int:
		n = v
	case string:
		var err error
		if n, err = choice(f, k.Name, v); err != nil {
			return err
		}
	case []any:
		for i, x := range v {
			at[i] = byte(x.(int))
		}
		return set()
	}
	if k.Twice {
		other := 0
		if n == 0 {
			other = 1
		}
		putWord(at, uint64(other))
		_ = set()
		b = element(k.Name, elemSize)
		at = b[72:]
	}
	// A control with two channels takes the same for both.
	info := element(k.Name, 272)
	if err := ctl(f, iowr('U', 0x11, 272), unsafe.Pointer(&info[0])); err != nil {
		return fmt.Errorf("%q: %w", k.Name, err)
	}
	wide := word
	if binary.LittleEndian.Uint32(info[64:]) == 3 { // a list
		wide = 4
	}
	for i := range min(int(binary.LittleEndian.Uint32(info[72:])), 8) {
		if wide == 4 {
			binary.LittleEndian.PutUint32(at[i*4:], uint32(n))
		} else {
			putWord(at[i*word:], uint64(n))
		}
	}
	return set()
}

// choice finds a word in a control's list.
func choice(f *os.File, name, want string) (int, error) {
	var all []string
	for i := 0; i < 256; i++ {
		b := element(name, 272) // id, type, access, count, owner, then a union that starts at 80
		binary.LittleEndian.PutUint32(b[84:], uint32(i))
		if err := ctl(f, iowr('U', 0x11, 272), unsafe.Pointer(&b[0])); err != nil {
			return 0, fmt.Errorf("%q: %w", name, err)
		}
		if binary.LittleEndian.Uint32(b[64:]) != 3 {
			return 0, fmt.Errorf("%q takes a number, not %q", name, want)
		}
		is := string(b[88:152])
		for j := range is {
			if is[j] == 0 {
				is = is[:j]
				break
			}
		}
		if is == want {
			return i, nil
		}
		all = append(all, is)
		if i+1 >= int(binary.LittleEndian.Uint32(b[80:])) {
			break
		}
	}
	return 0, fmt.Errorf("%q has no %q, only %q", name, want, all)
}
