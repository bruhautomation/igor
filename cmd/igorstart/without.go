package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

// takeOut takes a property out of the kernel's device tree in an image that is in its place already, and writes only
// the few blocks that become others: a power cut then finds the image as it was or as it will be, and has next to no
// time to find anything else. It only touches an image that is what build makes of its parts. It says how many blocks it wrote.
func takeOut(path, name string) (int, error) {
	m, err := read(path)
	if err != nil {
		return 0, err
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	start := make([]byte, min(binary.LittleEndian.Uint32(m.head[atInitrd:]), 64<<20))
	if _, err := f.ReadAt(start, int64(m.page+m.pages(len(m.kernel)))); err != nil {
		return 0, fmt.Errorf("%s is not whole: %w", path, err)
	}
	words, _, _ := bytes.Cut(m.head[atCmdline:atCmdline+cmdlineSize], []byte{0})
	old, err := m.with(start, string(words))
	if err != nil {
		return 0, err
	}
	there := make([]byte, len(old))
	if _, err := io.ReadFull(io.NewSectionReader(f, 0, int64(len(old))), there); err != nil {
		return 0, fmt.Errorf("%s is not whole: %w", path, err)
	}
	if !bytes.Equal(there, old) {
		return 0, errors.New("what is there was not made here, so it stays as it is")
	}
	if off(m.kernel, name)+off(m.tree, name) == 0 {
		return 0, nil
	}
	img, err := m.with(start, string(words))
	if err != nil {
		return 0, err
	}
	if len(img) != len(old) {
		return 0, errors.New("it would have another size")
	}
	const block = 4096
	n := 0
	for at := 0; at < len(img); at += block {
		end := min(at+block, len(img))
		if bytes.Equal(img[at:end], old[at:end]) {
			continue
		}
		if _, err := f.WriteAt(img[at:end], int64(at)); err != nil {
			f.WriteAt(old[at:end], int64(at))
			return n, err
		}
		n++
	}
	return n, f.Sync()
}
