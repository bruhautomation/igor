package main

import (
	"bytes"
	"encoding/binary"
	"strings"
)

// off takes a property out of every device tree in b, which is a kernel with its trees behind it, or a tree alone.
// The format has a word that means nothing, for exactly this: not a byte moves, so whatever finds its way by
// where things are still does. It says how many it took out.
func off(b []byte, name string) (n int) {
	for at := 0; ; at++ {
		i := bytes.Index(b[at:], []byte{0xd0, 0x0d, 0xfe, 0xed})
		if i < 0 {
			return n
		}
		at += i
		for _, p := range properties(b[at:], name) {
			for q := p[0]; q < p[1]; q += 4 {
				binary.BigEndian.PutUint32(b[at+q:], treeNothing)
			}
			n++
		}
	}
}

const (
	treeNode, treeNodeEnd, treeProperty, treeNothing, treeEnd = 1, 2, 3, 4, 9

	treeHead = 40 // the size of its header, since version 17
)

// properties is where those of this name begin and end. A tree that does not read well to its very end has none:
// the four bytes one begins with can be anywhere in a kernel.
func properties(b []byte, name string) (found [][2]int) {
	if len(b) < treeHead {
		return nil
	}
	// Nothing is this large, and on a 32-bit processor more would come out below zero.
	word := func(at int) int { return int(min(binary.BigEndian.Uint32(b[at:]), 1<<30)) }
	size, at, names, version, oldest := word(4), word(8), word(12), word(20), word(24)
	if size > len(b) || size < treeHead || version < 17 || oldest > 17 || at%4 != 0 || at < treeHead || at > size || names > size {
		return nil
	}
	b = b[:size]
	for depth := 0; at+4 <= size; {
		what, from := word(at), at
		at += 4
		switch what {
		case treeNode:
			end := bytes.IndexByte(b[at:], 0)
			if end < 0 {
				return nil
			}
			at, depth = (at+end+4)&^3, depth+1
		case treeNodeEnd:
			if depth--; depth < 0 {
				return nil
			}
		case treeProperty:
			if at+8 > size {
				return nil
			}
			long, called := word(at), names+word(at+4)
			if long > size-at-8 || called >= size {
				return nil
			}
			at = (at + 8 + long + 3) &^ 3
			if s, _, ok := strings.Cut(string(b[called:min(size, called+len(name)+1)]), "\x00"); ok && s == name && at <= size {
				found = append(found, [2]int{from, at})
			}
		case treeNothing:
		case treeEnd:
			if depth != 0 {
				return nil
			}
			return found
		default:
			return nil
		}
	}
	return nil
}
