package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func keep(t *testing.T, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// maker is an image as a device has it from its maker.
func maker(version uint32, kernel []byte) []byte {
	h := make([]byte, 2048)
	copy(h, "ANDROID!")
	for at, v := range map[int]uint32{8: uint32(len(kernel)), 12: 0x40008000, 16: 5, 20: 0x46000000, 32: 0x48000000, 36: 2048, 40: version} {
		binary.LittleEndian.PutUint32(h[at:], v)
	}
	copy(h[64:], "their own words")
	img := append(h, kernel...)
	img = append(img, make([]byte, -len(img)&2047)...)
	return append(append(img, "older"...), make([]byte, 5000)...)
}

func TestBootImage(t *testing.T) {
	kernel := bytes.Repeat([]byte("kernel"), 700)
	for _, version := range []uint32{0, 1, 0x20040134} {
		like := keep(t, "like", maker(version, kernel))
		start := bytes.Repeat([]byte("start"), 500) // not a multiple of four
		start = append(start, 1)
		out := filepath.Join(t.TempDir(), "out")
		if err := build(like, "", keep(t, "initrd", start), "igor.installed a=b", []string{"lib/firmware/x.bin=" + keep(t, "x", []byte("mine"))}, 1<<20, out); err != nil {
			t.Fatal(err)
		}
		img, _ := os.ReadFile(out)
		m, err := read(out)
		if err != nil || !bytes.Equal(m.kernel, kernel) {
			t.Fatalf("the kernel is not as it was: %v", err)
		}
		if a, b := img[12:16], maker(version, kernel)[12:16]; !bytes.Equal(a, b) || !bytes.Equal(img[20:24], []byte{0, 0, 0, 0x46}) {
			t.Error("the places in memory changed")
		}
		if got := string(bytes.TrimRight(img[64:576], "\x00")); got != "igor.installed a=b" {
			t.Errorf("the command line is %q", got)
		}
		size := int(binary.LittleEndian.Uint32(img[16:]))
		ramdisk := img[2048+m.pages(len(kernel)):][:size]
		if !bytes.HasPrefix(ramdisk, start) {
			t.Error("the start-up system is not as it was")
		}
		own := ramdisk[(len(start)+3)/4*4:]
		if !bytes.HasPrefix(own, []byte("070701")) || !bytes.Contains(own, []byte("lib/firmware/x.bin\x00")) || !bytes.Contains(own, []byte("mine")) || !bytes.Contains(own, []byte("TRAILER!!!")) {
			t.Error("the unit's own file is not in it")
		}
		sum := sha1.New()
		for _, p := range [][]byte{kernel, ramdisk, nil, nil} {
			sum.Write(p)
			binary.Write(sum, binary.LittleEndian, uint32(len(p)))
		}
		if !bytes.Equal(img[576:596], sum.Sum(nil)) || len(img)%2048 != 0 {
			t.Error("the sum is wrong")
		}
	}
}

func TestBootImageRefuses(t *testing.T) {
	kernel := make([]byte, 5000)
	like, start := keep(t, "like", maker(0, kernel)), keep(t, "initrd", []byte("start"))
	out := filepath.Join(t.TempDir(), "out")
	for what, err := range map[string]error{
		"no image":       build(keep(t, "zero", make([]byte, 9000)), "", start, "", nil, 1<<20, out),
		"cut off":        build(keep(t, "cut", maker(0, kernel)[:4000]), "", start, "", nil, 1<<20, out),
		"no room":        build(like, "", start, "", nil, 5000, out),
		"too many words": build(like, "", start, strings.Repeat("a", 512), nil, 1<<20, out),
		"outside":        build(like, "", start, "", []string{"../x=" + start}, 1<<20, out),
	} {
		if err == nil {
			t.Error("taken all the same: ", what)
		}
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("something was written")
	}
}
