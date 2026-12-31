package linux

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

// A radio for Bluetooth is a line that carries packets both ways. Some makers' kernels have it as a file. Others
// have Bluetooth of their own, and would rather keep the radio to themselves: from those it is borrowed whole, by a
// helper with the right to do it, which hands it to the program. See Radio and base/start.

// RadioDoor is where the helper listens.
const RadioDoor = "/run/igor-bluetooth"

// RadioFile opens a radio that is a file.
func RadioFile(path string) func() (io.ReadWriteCloser, error) {
	return func() (io.ReadWriteCloser, error) {
		return os.OpenFile(path, os.O_RDWR|unix.O_NONBLOCK, 0)
	}
}

// RadioFrom gets the radio from the helper that listens there.
func RadioFrom(door string) func() (io.ReadWriteCloser, error) {
	return func() (io.ReadWriteCloser, error) {
		c, err := net.DialTimeout("unix", door, 3*time.Second)
		if errors.Is(err, os.ErrNotExist) {
			return nil, errors.New("the system under this version of Igor is older and cannot lend it the radio")
		}
		if err != nil {
			return nil, err
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(15 * time.Second))
		b, extra := make([]byte, 200), make([]byte, unix.CmsgSpace(4))
		n, m, _, _, err := c.(*net.UnixConn).ReadMsgUnix(b, extra)
		if err != nil {
			return nil, err
		}
		if m == 0 {
			return nil, errors.New(string(b[:n]))
		}
		all, err := unix.ParseSocketControlMessage(extra[:m])
		if err != nil || len(all) == 0 {
			return nil, fmt.Errorf("the helper sent something else: %w", err)
		}
		fds, err := unix.ParseUnixRights(&all[0])
		if err != nil || len(fds) != 1 {
			return nil, fmt.Errorf("the helper sent something else: %w", err)
		}
		if err := unix.SetNonblock(fds[0], true); err != nil {
			_ = unix.Close(fds[0])
			return nil, err
		}
		return os.NewFile(uintptr(fds[0]), "bluetooth"), nil
	}
}

// Radio is the helper: it listens at the door and hands out the kernel's first radio. It is the one thing here that
// runs as root, and it does nothing else. Only user may come to the door.
func Radio(door string, user int) error {
	_ = os.Remove(door)
	l, err := net.Listen("unix", door)
	if err != nil {
		return err
	}
	defer l.Close()
	if err := errors.Join(os.Chmod(door, 0o600), os.Chown(door, user, user)); err != nil {
		return err
	}
	for {
		c, err := l.Accept()
		if err != nil {
			return err
		}
		fd, err := borrow()
		if err != nil {
			slog.Warn("The radio cannot be had now", "err", err)
			_, _ = c.Write([]byte(err.Error()))
		} else {
			_, _, err = c.(*net.UnixConn).WriteMsgUnix([]byte("radio"), unix.UnixRights(fd), nil)
			_ = unix.Close(fd)
			slog.Info("The radio is lent", "err", err)
		}
		_ = c.Close()
	}
}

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
