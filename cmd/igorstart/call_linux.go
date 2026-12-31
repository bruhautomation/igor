package main

import (
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

// data hands bytes to a driver, which copies them before the call comes back.
func data(f *os.File, what uint, b []byte) error {
	_, _, e := unix.Syscall(unix.SYS_IOCTL, f.Fd(), uintptr(what), uintptr(unsafe.Pointer(&b[0])))
	if e != 0 {
		return e
	}
	return nil
}

func name(f *os.File, s string) error           { return data(f, tellFolder, append([]byte(s), 0)) }
func give(f *os.File, what uint, p *part) error { return data(f, what, p.bytes()) }
