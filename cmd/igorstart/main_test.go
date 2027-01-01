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
		if err := build(like, "", keep(t, "initrd", start), "igor.installed a=b", []string{"lib/firmware/x.bin=" + keep(t, "x", []byte("mine"))}, nil, 1<<20, out); err != nil {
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

// Version 2 has the device tree in the image as well, and some have changes to it.
func TestBootImageWithTree(t *testing.T) {
	kernel, tree := bytes.Repeat([]byte("kernel"), 700), bytes.Repeat([]byte("tree"), 900)
	for _, over := range [][]byte{nil, bytes.Repeat([]byte("over"), 1300)} {
		h := maker(2, kernel)[:2048]
		at := 2048 + 6144 + 2048 // the kernel's pages, and one for the start-up system
		binary.LittleEndian.PutUint32(h[1644:], 1660)
		binary.LittleEndian.PutUint32(h[1648:], uint32(len(tree)))
		binary.LittleEndian.PutUint64(h[1652:], 0x47880000)
		if over != nil {
			binary.LittleEndian.PutUint32(h[1632:], uint32(len(over)))
			binary.LittleEndian.PutUint64(h[1636:], uint64(at))
		}
		img := h
		for _, p := range [][]byte{kernel, []byte("older"), over, tree} {
			img = append(append(img, p...), make([]byte, -len(p)&2047)...)
		}
		img = append(img, make([]byte, 4096)...)
		start := bytes.Repeat([]byte("start"), 1000)
		out := filepath.Join(t.TempDir(), "out")
		if err := build(keep(t, "like", img), "", keep(t, "initrd", start), "igor.installed", nil, nil, 1<<20, out); err != nil {
			t.Fatal(err)
		}
		m, err := read(out)
		if err != nil || !bytes.Equal(m.kernel, kernel) || !bytes.Equal(m.tree, tree) || !bytes.Equal(m.over, over) {
			t.Fatalf("something got lost: %v, %d %d %d", err, len(m.kernel), len(m.tree), len(m.over))
		}
		b, _ := os.ReadFile(out)
		if !bytes.Equal(b[1644:1660], h[1644:1660]) {
			t.Error("the tree's size or its place in memory changed")
		}
		if over != nil {
			if at := binary.LittleEndian.Uint64(b[1636:]); !bytes.HasPrefix(b[at:], over) {
				t.Error("the changes to the tree are not where the header says")
			}
		}
		sum := sha1.New()
		for _, p := range [][]byte{kernel, start, nil, over, tree} {
			sum.Write(p)
			binary.Write(sum, binary.LittleEndian, uint32(len(p)))
		}
		if !bytes.Equal(b[576:596], sum.Sum(nil)) || len(b)%2048 != 0 {
			t.Error("the sum is wrong")
		}
		cut := img[:len(img)-4096-3000]
		if build(keep(t, "cut", cut), "", keep(t, "initrd", start), "", nil, nil, 1<<20, out) == nil {
			t.Error("a tree that is not whole was taken")
		}
	}
}

func TestBootImageRefuses(t *testing.T) {
	kernel := make([]byte, 5000)
	like, start := keep(t, "like", maker(0, kernel)), keep(t, "initrd", []byte("start"))
	out := filepath.Join(t.TempDir(), "out")
	for what, err := range map[string]error{
		"no image":       build(keep(t, "zero", make([]byte, 9000)), "", start, "", nil, nil, 1<<20, out),
		"cut off":        build(keep(t, "cut", maker(0, kernel)[:4000]), "", start, "", nil, nil, 1<<20, out),
		"no room":        build(like, "", start, "", nil, nil, 5000, out),
		"too many words": build(like, "", start, strings.Repeat("a", 512), nil, nil, 1<<20, out),
		"outside":        build(like, "", start, "", []string{"../x=" + start}, nil, 1<<20, out),
	} {
		if err == nil {
			t.Error("taken all the same: ", what)
		}
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("something was written")
	}
}
