//go:build linux

package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// Some chips have their radios inside. The drivers are in the maker's kernel, but do nothing until a program has
// told them which chip they are on, and has answered their question for the radio's own software. The numbers
// are those of the drivers' interface.
const (
	askChip   = 2<<30 | 4<<16 | 'w'<<8 | 3 // which chip is this
	tellChip  = 1<<30 | 4<<16 | 'w'<<8 | 1
	startOver = 2<<30 | 4<<16 | 'w'<<8 | 5
	register  = 2<<30 | 4<<16 | 'w'<<8 | 4

	tellFolder = 1<<30 | 4<<16 | 0xa0<<8 | 4
	tellLink   = 1<<30 | 4<<16 | 0xa0<<8 | 5
	tellCount  = 1<<30 | 4<<16 | 0xa0<<8 | 14
	tellPart   = 1<<30 | 4<<16 | 0xa0<<8 | 15

	inside = 2<<4 | 3 // the link of a radio that is in the chip itself
)

// call is one request to a driver. Its argument is a number, or the address of data.
func call(f *os.File, what uint, arg uintptr) (int, error) {
	r, _, e := unix.Syscall(unix.SYS_IOCTL, f.Fd(), uintptr(what), arg)
	if e != 0 {
		return 0, e
	}
	return int(r), nil
}

// open opens a driver's device, which nothing else makes a node for.
func open(path string, major, minor uint32) (*os.File, error) {
	if err := node(path, major, minor); err != nil {
		return nil, err
	}
	return os.OpenFile(path, os.O_RDWR, 0)
}

func node(path string, major, minor uint32) error {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		if err := unix.Mknod(path, unix.S_IFCHR|0o600, int(unix.Mkdev(major, minor))); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	return nil
}

// number finds a driver's number in the kernel's list of them.
func number(devices, name string) (uint32, bool) {
	for l := range strings.Lines(devices) {
		if f := strings.Fields(l); len(f) == 2 && f[1] == name {
			n, err := strconv.Atoi(f[0])
			return uint32(n), err == nil
		}
	}
	return 0, false
}

func driver(name string) (uint32, bool) {
	b, _ := os.ReadFile("/proc/devices")
	return number(string(b), name)
}

const main_, wifi, tooth = "mtk_stp_wmt", "mtk_wmt_WIFI_chrdev", "mtk_stp_BT_chrdev"

// chip brings the drivers to life: once in each start of the device.
func chip() error {
	if _, ok := driver(main_); ok {
		return nil
	}
	n, ok := driver("wmtdetect")
	if !ok {
		n = 154
	}
	f, err := open("/dev/wmtdetect", n, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	// Only the radio inside is asked for: looking for one outside, which is not there, brings this kernel down.
	id, err := call(f, askChip, 0)
	if err != nil {
		return fmt.Errorf("which chip: %w", err)
	}
	if id < 0x6000 || id > 0x9000 {
		return fmt.Errorf("the chip says it is %#x", id)
	}
	for _, step := range []uint{tellChip, startOver} {
		if _, err := call(f, step, uintptr(id)); err != nil {
			return fmt.Errorf("starting the drivers (%#x): %w", step, err)
		}
	}
	// This one says it failed, here as with the maker's own program, and has done its work all the same.
	_, err = call(f, register, uintptr(id))
	if _, ok := driver(main_); !ok {
		return fmt.Errorf("the drivers did not start: %w", err)
	}
	return nil
}

// part is a file of the radio's software as the driver wants to be told of it.
type part struct {
	Order uint32
	Where [4]byte
	Path  [256]byte
}

// parts are the files in a folder. The radio takes the last of them first, and each says by itself where it goes.
func parts(folder string) (out []part, err error) {
	files, _ := filepath.Glob(filepath.Join(folder, "*_hdr.bin"))
	slices.Sort(files)
	for i, f := range files {
		p := part{Order: uint32(len(files) - i)}
		if copy(p.Path[:len(p.Path)-1], f) != len(f) {
			return nil, fmt.Errorf("%s: too long a name", f)
		}
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		if len(b) < 28 {
			return nil, fmt.Errorf("%s is not whole", f)
		}
		copy(p.Where[2:], b[26:28])
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("the radio's software is not in %s", folder)
	}
	return out, nil
}

// radio wakes the Wi-Fi, and then answers its driver for good: it asks again whenever the radio starts over.
func radio(folder string) error {
	files, err := parts(folder)
	if err != nil {
		return err
	}
	if err := chip(); err != nil {
		return err
	}
	n, _ := driver(main_)
	f, err := open("/dev/stpwmt", n, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := name(f, folder+"/"); err != nil {
		log.Print("the folder's name was not taken: ", err)
	}
	if _, err := call(f, tellLink, inside); err != nil {
		return fmt.Errorf("the link to the radio: %w", err)
	}
	if n, ok := driver(tooth); ok { // the program is an ordinary user, and nothing else makes this node either
		if err := node("/dev/stpbt", n, 0); err != nil {
			log.Print("Bluetooth: ", err)
		} else if err := os.Chown("/dev/stpbt", 1000, 1000); err != nil {
			log.Print("Bluetooth: ", err)
		}
	}
	go func() {
		n, ok := driver(wifi)
		if !ok {
			n = 153
		}
		w, err := open("/dev/wmtWifi", n, 0)
		if err == nil {
			_, err = w.WriteString("1") // comes back when the radio runs, some thirteen seconds later
			w.Close()
		}
		log.Print("Wi-Fi switched on: ", err)
	}()
	ask := []unix.PollFd{{Fd: int32(f.Fd()), Events: unix.POLLIN}}
	b := make([]byte, 256)
	for {
		if _, err := unix.Poll(ask, 60000); err != nil && err != unix.EINTR {
			return err
		}
		if ask[0].Revents&unix.POLLIN == 0 {
			continue
		}
		n, err := unix.Read(int(f.Fd()), b)
		if err != nil && err != unix.EINTR {
			return err
		}
		q := strings.Trim(string(b[:max(n, 0)]), "\x00\r\n ")
		if q == "" { // it says there is something to read when there is not
			time.Sleep(200 * time.Millisecond)
			continue
		}
		say := "fail"
		if strings.HasPrefix(q, "srh_patch") {
			if err := hand(f, files); err != nil {
				log.Print("the radio's software: ", err)
			} else {
				say = "ok"
			}
		}
		log.Printf("the radio asks for %q: %s", q, say)
		if _, err := f.WriteString(say); err != nil {
			log.Print(err)
		}
	}
}

func hand(f *os.File, files []part) error {
	if _, err := call(f, tellCount, uintptr(len(files))); err != nil {
		return err
	}
	for i := range files {
		if err := give(f, tellPart, &files[i]); err != nil {
			return err
		}
	}
	return nil
}

func (p part) bytes() []byte {
	b := binary.NativeEndian.AppendUint32(nil, p.Order)
	return append(append(b, p.Where[:]...), p.Path[:]...)
}
