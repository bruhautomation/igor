package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// An Android boot image: a page that says what is where, then the kernel, then the start-up system, each
// beginning on a page of its own.
type image struct {
	head    []byte // the first page
	page    int
	version uint32 // of the layout: 0, 1 or 2
	kernel  []byte
	tree    []byte // the device tree, in version 2
	over    []byte // changes to it, which some makers put into the image of their recovery system
}

const (
	atKernel, atInitrd, atSecond = 8, 16, 24 // their sizes; each is followed by its place in memory
	atPage, atVersion            = 36, 40
	atCmdline, cmdlineSize       = 64, 512
	atSum                        = 576
	atMore, moreSize             = 608, 1024  // more of the command line
	atRecovery, atHead           = 1632, 1644 // the changes to the device tree: how long, and where in the image
	atTree                       = 1648
)

func (m image) pages(n int) int { return (n + m.page - 1) / m.page * m.page }

func read(path string) (m image, err error) {
	f, err := os.Open(path)
	if err != nil {
		return m, err
	}
	defer f.Close()
	head := make([]byte, 2048)
	if _, err := io.ReadFull(f, head); err != nil || !bytes.HasPrefix(head, []byte("ANDROID!")) {
		return m, fmt.Errorf("%s holds nothing that can be started", path)
	}
	at := func(i int) uint32 { return binary.LittleEndian.Uint32(head[i:]) }
	m.page, m.version = int(at(atPage)), at(atVersion)
	if m.version > 2 {
		m.version = 0 // before there were versions, makers kept other things there
	}
	size := int(at(atKernel))
	if m.page != 2048 && m.page != 4096 || size == 0 || size > 64<<20 {
		return m, fmt.Errorf("%s is not laid out as expected", path)
	}
	m.head = make([]byte, m.page)
	copy(m.head, head)
	m.kernel = make([]byte, size)
	if _, err := f.ReadAt(m.kernel, int64(m.page)); err != nil {
		return m, fmt.Errorf("%s is not whole: %w", path, err)
	}
	if m.version == 0 {
		return m, nil
	}
	next := int64(m.page) + int64(m.pages(size)+m.pages(int(at(atInitrd)))+m.pages(int(at(atSecond))))
	more := func(what string, n int) ([]byte, error) {
		if n > 32<<20 {
			return nil, fmt.Errorf("%s: %s is not laid out as expected", path, what)
		}
		b := make([]byte, n)
		if _, err := f.ReadAt(b, next); err != nil && n > 0 {
			return nil, fmt.Errorf("%s: %s is not whole: %w", path, what, err)
		}
		next += int64(m.pages(n))
		return b, nil
	}
	if m.version == 1 {
		return m, nil
	}
	if m.over, err = more("what changes the device tree", int(at(atRecovery))); err == nil {
		m.tree, err = more("the device tree", int(at(atTree)))
	}
	return m, err
}

// build writes an image like another one, with its own start-up system, and without the properties in without.
func build(like, kernel, initrd, cmdline string, adds, without []string, most int, out string) error {
	m, err := read(like)
	if err != nil {
		return err
	}
	if kernel != "" {
		if m.kernel, err = os.ReadFile(kernel); err != nil {
			return err
		}
	}
	for _, name := range without {
		off(m.kernel, name)
		off(m.tree, name)
	}
	start, err := os.ReadFile(initrd)
	if err != nil {
		return err
	}
	if len(adds) > 0 {
		more, err := archive(adds)
		if err != nil {
			return err
		}
		// The kernel unpacks one archive after the other; each begins at a multiple of four.
		start = append(append(start, make([]byte, -len(start)&3)...), more...)
	}
	img, err := m.with(start, cmdline)
	if err != nil {
		return err
	}
	if len(img) > most {
		return fmt.Errorf("it would be %d bytes, and there is room for %d", len(img), most)
	}
	return os.WriteFile(out, img, 0o600)
}

func (m image) with(start []byte, cmdline string) ([]byte, error) {
	if len(cmdline) >= cmdlineSize {
		return nil, errors.New("the kernel's command line is too long")
	}
	h := bytes.Clone(m.head)
	put := func(at int, v int) { binary.LittleEndian.PutUint32(h[at:], uint32(v)) }
	put(atKernel, len(m.kernel))
	put(atInitrd, len(start))
	put(atSecond, 0)
	clear(h[atCmdline : atCmdline+cmdlineSize])
	copy(h[atCmdline:], cmdline)
	clear(h[atMore : atMore+moreSize])
	parts := [][]byte{m.kernel, start, nil}
	if m.version > 0 {
		clear(h[atRecovery:atHead])
	}
	parts = append(parts, m.over)
	at := m.page + m.pages(len(m.kernel)) + m.pages(len(start))
	if len(m.over) > 0 {
		put(atRecovery, len(m.over))
		put(atRecovery+4, at)
	}
	if m.version > 1 {
		put(atTree, len(m.tree))
		parts = append(parts, m.tree)
	}
	sum := sha1.New()
	for _, p := range parts {
		sum.Write(p)
		binary.Write(sum, binary.LittleEndian, uint32(len(p)))
	}
	clear(h[atSum : atSum+32])
	copy(h[atSum:], sum.Sum(nil))
	img := make([]byte, at+m.pages(len(m.over))+m.pages(len(m.tree)))
	copy(img, h)
	copy(img[m.page:], m.kernel)
	copy(img[m.page+m.pages(len(m.kernel)):], start)
	copy(img[at:], m.over)
	copy(img[at+m.pages(len(m.over)):], m.tree)
	return img, nil
}

// archive makes one the kernel can unpack (cpio, "newc") of path=file.
func archive(adds []string) ([]byte, error) {
	var b bytes.Buffer
	n := 0
	entry := func(path string, mode int, data []byte) {
		n++
		fmt.Fprintf(&b, "070701%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X", 0x1000+n, mode, 0, 0, 1, 0, len(data), 0, 0, 0, 0, len(path)+1, 0)
		b.WriteString(path + "\x00")
		b.Write(make([]byte, -b.Len()&3))
		b.Write(data)
		b.Write(make([]byte, -b.Len()&3))
	}
	for _, a := range adds {
		path, file, ok := strings.Cut(a, "=")
		if !ok || strings.HasPrefix(path, "/") || strings.Contains(path, "..") {
			return nil, fmt.Errorf("%q is not path=file", a)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		dirs := strings.Split(path, "/")
		for i := 1; i < len(dirs); i++ {
			entry(strings.Join(dirs[:i], "/"), 0o040755, nil)
		}
		entry(path, 0o100644, data)
	}
	entry("TRAILER!!!", 0, nil)
	return b.Bytes(), nil
}
