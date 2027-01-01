package linux

import (
	"errors"
	"fmt"
	"time"

	"golang.org/x/sys/unix"
)

// borrow takes the kernel's first radio, whole.
func borrow() (int, error) {
	var last error
	for range 20 { // it is busy with itself for a moment after the start
		fd, err := unix.Socket(unix.AF_BLUETOOTH, unix.SOCK_RAW|unix.SOCK_CLOEXEC, unix.BTPROTO_HCI)
		if err != nil {
			return 0, fmt.Errorf("this kernel has no Bluetooth: %w", err)
		}
		if err = unix.Bind(fd, &unix.SockaddrHCI{Dev: 0, Channel: unix.HCI_CHANNEL_USER}); err == nil {
			return fd, nil
		}
		_ = unix.Close(fd)
		if last = err; !errors.Is(err, unix.EBUSY) {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	return 0, fmt.Errorf("the kernel's radio: %w", last)
}
