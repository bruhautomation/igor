package helper

import "golang.org/x/sys/unix"

// shared is memory that another program can see too, through the file that comes with it.
func shared(size int) (fd int, mem []byte, err error) {
	if fd, err = unix.MemfdCreate("picture", unix.MFD_CLOEXEC); err != nil {
		return -1, nil, err
	}
	if err = unix.Ftruncate(fd, int64(size)); err == nil {
		mem, err = unix.Mmap(fd, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	}
	if err != nil {
		unix.Close(fd)
		return -1, nil, err
	}
	return fd, mem, nil
}
