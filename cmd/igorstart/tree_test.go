package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// lightTree makes a device tree with one part in it that has these properties.
func lightTree(props ...[2]string) []byte {
	var body, names bytes.Buffer
	word := func(v ...int) {
		for _, x := range v {
			binary.Write(&body, binary.BigEndian, uint32(x))
		}
	}
	text := func(s string) { body.WriteString(s); body.Write(make([]byte, -body.Len()&3)) }
	word(treeNode)
	text("\x00")
	word(treeNode)
	text("lights@3F\x00")
	for _, p := range props {
		word(treeProperty, len(p[1]), names.Len())
		text(p[1])
		names.WriteString(p[0] + "\x00")
	}
	word(treeNodeEnd, treeNodeEnd, treeEnd)
	b := make([]byte, treeHead)
	for i, v := range []uint32{0xd00dfeed, uint32(treeHead + body.Len() + names.Len()), treeHead, uint32(treeHead + body.Len()), 0, 17, 16, 0, uint32(names.Len()), uint32(body.Len())} {
		binary.BigEndian.PutUint32(b[i*4:], v)
	}
	return append(append(b, body.Bytes()...), names.Bytes()...)
}

func TestOff(t *testing.T) {
	with := lightTree([2]string{"compatible", "a,light\x00"}, [2]string{"play", ""}, [2]string{"play-more", "x"}, [2]string{"reg", "\x00\x00\x00\x3f"})
	without := lightTree([2]string{"compatible", "a,light\x00"}, [2]string{"reg", "\x00\x00\x00\x3f"})
	junk := append([]byte("a kernel \xd0\x0d\xfe\xed"), bytes.Repeat([]byte{0xff}, 61)...) // the same four bytes, and no tree; what follows lies at an odd place
	b := bytes.Join([][]byte{junk, with, without, with, []byte("the end")}, nil)
	was := bytes.Clone(b)
	if n := off(b, "play"); n != 2 {
		t.Fatalf("%d taken out, not 2", n)
	}
	changed := 0
	for i := range b {
		if b[i] != was[i] {
			changed++
		}
	}
	if len(b) != len(was) || changed == 0 || changed > 2*12 {
		t.Errorf("%d bytes are others, of %d and %d", changed, len(was), len(b))
	}
	for name, n := range map[string]int{"play": 0, "play-more": 2, "compatible": 3, "reg": 3, "more": 0} {
		if got := off(bytes.Clone(b), name); got != n {
			t.Errorf("%s is there %d times, not %d", name, got, n)
		}
	}
	if again := bytes.Clone(b); off(again, "play") != 0 || !bytes.Equal(again, b) {
		t.Error("a second time changed something")
	}
}

// A tree that is cut short, or says what cannot be, is left alone and does no harm.
func TestOffBroken(t *testing.T) {
	good := lightTree([2]string{"play", "12345"})
	for n := range good {
		b := bytes.Clone(good[:n])
		if off(b, "play") != 0 || !bytes.Equal(b, good[:n]) {
			t.Fatalf("one of %d bytes was changed", n)
		}
	}
	for at := 4; at < len(good); at++ {
		for _, v := range []byte{0, 1, 0x7f, 0xff} {
			b := bytes.Clone(good)
			b[at] = v
			off(b, "play") // it only must not fall over
		}
	}
}

func TestBootImageOff(t *testing.T) {
	kernel := append(bytes.Repeat([]byte("kernel"), 700), lightTree([2]string{"play", ""}, [2]string{"reg", "1234"})...)
	out := filepath.Join(t.TempDir(), "out")
	if err := build(keep(t, "like", maker(0, []byte("another"))), keep(t, "kernel", kernel), keep(t, "initrd", []byte("start")), "x", nil, []string{"play", "never-there"}, 1<<20, out); err != nil {
		t.Fatal(err)
	}
	m, err := read(out)
	if err != nil || len(m.kernel) != len(kernel) || off(bytes.Clone(m.kernel), "play") != 0 || off(bytes.Clone(m.kernel), "reg") != 1 {
		t.Errorf("the kernel in the image: %v", err)
	}
	if b, _ := os.ReadFile(out); len(b)%2048 != 0 {
		t.Error("the image is not in whole pages")
	}
}
