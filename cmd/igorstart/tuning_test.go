package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestTuning(t *testing.T) {
	w := func(r, v byte) []byte { return []byte{r, 0, 0, 0, v, 0, 0, 0, 0, 0, 0, 0} }
	var kernel, want bytes.Buffer
	kernel.WriteString("something before....")
	for speaker := range byte(2) {
		for _, x := range wakes {
			kernel.Write(w(x[0], x[1]))
		}
		kernel.Write(w(9, 9))
		kernel.Write(w(awake[0], awake[1]))
		for i := range 150 {
			r, v := byte(i), byte(i)^speaker
			kernel.Write(w(r, v))
			if speaker == 1 {
				want.Write([]byte{r, v})
			}
			if i == 70 {
				kernel.Write(w(pause, 5))
			}
		}
	}
	kernel.Write(w(1, 1)) // looks like more of it
	kernel.Write(bytes.Repeat([]byte{0xff}, 40))

	sum := sha256.Sum256(want.Bytes())
	k := hex.EncodeToString(sum[:])
	tunings[k] = 1
	defer delete(tunings, k)

	// A device tree with one amplifier that is off and one that is on.
	names := "compatible\x00status\x00speaker-config\x00"
	var s bytes.Buffer
	be := func(v ...uint32) { binary.Write(&s, binary.BigEndian, v) }
	say := func(name uint32, value string) {
		be(3, uint32(len(value)), name)
		s.WriteString(value)
		s.Write(make([]byte, -len(value)&3))
	}
	be(1, 0)
	say(0, "some,board\x00some,chip\x00")
	for i, status := range []string{"disabled\x00", "okay\x00"} {
		be(1)
		s.WriteString("amp\x00")
		say(0, "x,y\x00ti,tas5805m\x00")
		say(11, status)
		say(18, "\x00\x00\x00"+string(rune(i)))
		be(2)
	}
	be(2, 9)
	var tree bytes.Buffer
	binary.Write(&tree, binary.BigEndian, []uint32{0xd00dfeed, uint32(40 + s.Len() + len(names)), 40, uint32(40 + s.Len()), 0, 17, 16, 0, 0, 0})
	tree.Write(s.Bytes())
	tree.WriteString(names)

	var packed bytes.Buffer
	z := gzip.NewWriter(&packed)
	z.Write(kernel.Bytes())
	z.Close()
	packed.Write(tree.Bytes())
	img := make([]byte, 2048, 2048+packed.Len())
	copy(img, "ANDROID!")
	binary.LittleEndian.PutUint32(img[atKernel:], uint32(packed.Len()))
	binary.LittleEndian.PutUint32(img[atPage:], 2048)
	path := filepath.Join(t.TempDir(), "boot")
	os.WriteFile(path, append(img, packed.Bytes()...), 0o600)

	got, err := tuning(path, "some,board")
	if err != nil || !bytes.Equal(got, want.Bytes()) {
		t.Fatalf("%d bytes, %v; want %d", len(got), err, want.Len())
	}
	if _, err := tuning(path, "another,board"); err == nil {
		t.Error("the tuning of another board was taken")
	}
	delete(tunings, k)
	if _, err := tuning(path, "some,board"); err == nil {
		t.Error("an unknown tuning was taken")
	}
}

func TestPlacedTuning(t *testing.T) {
	list := bytes.Repeat([]byte{1, 2}, 200)
	sum := sha256.Sum256(list)
	slot := func(n uint32, sum []byte) []byte {
		b := append([]byte("kernel T5DSPCF1"), binary.LittleEndian.AppendUint32(nil, n)...)
		return append(append(append(b, sum...), list...), "more"...)
	}
	if placed(slot(400, sum[:])) != nil {
		t.Error("one that nobody knows was taken")
	}
	k := hex.EncodeToString(sum[:])
	tunings[k] = 0
	defer delete(tunings, k)
	if !bytes.Equal(placed(slot(400, sum[:])), list) {
		t.Error("the one that is there was not found")
	}
	for _, b := range [][]byte{slot(398, sum[:]), slot(400, make([]byte, 32)), slot(1<<20, sum[:]), slot(400, sum[:])[:100], []byte("T5DSPCF1"), nil} {
		if placed(b) != nil {
			t.Error("a broken one was taken")
		}
	}
}
