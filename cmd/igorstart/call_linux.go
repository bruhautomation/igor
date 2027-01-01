package main

import (
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

// data hands bytes to a driver, which copies them before the call comes back.
func data(f *os.File, what uint, b []byte) error {
	var e unix.Errno
	for _, n := range numbers(what, unsafe.Sizeof(uintptr(0))) {
		if _, _, e = unix.Syscall(unix.SYS_IOCTL, f.Fd(), uintptr(n), uintptr(unsafe.Pointer(&b[0]))); e == 0 {
			return nil
		}
		if e != unix.EINVAL && e != unix.ENOTTY { // it knows the request, and something else is wrong
			break
		}
	}
	return e
}

// numbers are what a request may be called. The size of an address is part of the number: some drivers have the
// number of a 32-bit system on a 64-bit one too, others do not know it there.
func numbers(what uint, address uintptr) []uint {
	if address == 8 {
		return []uint{what, what&^(0x3fff<<16) | 8<<16}
	}
	return []uint{what}
}

func name(f *os.File, s string) error           { return data(f, tellFolder, append([]byte(s), 0)) }
func give(f *os.File, what uint, p *part) error { return data(f, what, p.bytes()) }
