package start

import (
	"time"

	"golang.org/x/sys/unix"
)

// Only one program may draw at a time. The first one listens at an address that is no file, and whoever calls there
// gets the ring: when the call ends, the first one has drawn for the last time.
const address = "@igor-ring"

// Give listens for the program that takes over. The channel is closed when it has called; let ends the call, once
// nothing more is drawn.
func Give() (taken <-chan struct{}, let func(), err error) { return give(address) }

func give(address string) (<-chan struct{}, func(), error) {
	s, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, nil, err
	}
	if err = unix.Bind(s, &unix.SockaddrUnix{Name: address}); err == nil {
		err = unix.Listen(s, 1)
	}
	if err != nil {
		unix.Close(s)
		return nil, nil, err
	}
	c, call := make(chan struct{}), -1
	go func() {
		for {
			f, _, err := unix.Accept(s)
			if err == unix.EINTR || err == unix.ECONNABORTED {
				continue
			}
			if err == nil {
				call = f
				close(c)
			}
			return
		}
	}()
	return c, func() {
		unix.Close(s)
		if call >= 0 {
			unix.Close(call)
		}
	}, nil
}

// Take asks for the ring and waits until it is free, which it is at once when nobody draws.
func Take() { take(address) }

func take(address string) {
	s, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return
	}
	defer unix.Close(s)
	wait := unix.NsecToTimeval(int64(time.Second))
	_ = unix.SetsockoptTimeval(s, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &wait)
	if unix.Connect(s, &unix.SockaddrUnix{Name: address}) == nil {
		_, _ = unix.Read(s, make([]byte, 1))
	}
}
