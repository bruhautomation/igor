//go:build library

// With the tag library this is not a program but a part of an app, for systems where an app may not start
// programs: Apple's. The app does the hardware over the same four connections as elsewhere, on a socket of
// its own. Build it with -buildmode=c-archive; there is no other use for it.

package main

// #include <stdlib.h>
import "C"

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"runtime/debug"
	"sync"
	"time"
	"unsafe"
)

var library struct {
	sync.Mutex
	stop context.CancelFunc
	over chan struct{}
}

// IgorStart runs Igor until IgorStop. at is where the app listens, a path; state is the folder for
// settings, models the one with the wake words, and zone the clock's zone, such as Europe/Paris. demo, when not
// 0, shows a made-up house instead of waiting for a Home Assistant. When it ends by itself, because the app closed its line or a person asked for that, it begins anew.
//
//export IgorStart
func IgorStart(at, state, models, zone *C.char, demo C.int) {
	a, s, m, z := C.GoString(at), C.GoString(state), C.GoString(models), C.GoString(zone)
	IgorStop()
	library.Lock()
	defer library.Unlock()
	leave = func(time.Duration) {}
	slog.SetDefault(slog.New(slog.NewTextHandler(&said, nil)))
	debug.SetGCPercent(60)
	debug.SetMemoryLimit(400 << 20) // the system ends an app that takes too much
	if p := place(z); p != nil {
		time.Local = p
	}
	ctx, stop := context.WithCancel(context.Background())
	over := make(chan struct{})
	library.stop, library.over = stop, over
	go func() {
		defer close(over)
		for wait := time.Second; ctx.Err() == nil; {
			began := time.Now()
			if err := run(ctx, "", a, s, m, ":8080", ":6054", ":8928", "", "", "", demo != 0); err != nil {
				slog.Error("Igor could not start", "err", err)
			}
			if wait = min(2*wait, 30*time.Second); time.Since(began) > time.Minute {
				wait = time.Second
			}
			select {
			case <-ctx.Done():
			case <-time.After(wait):
			}
		}
	}()
}

// IgorStop ends it, and waits for that a little.
//
//export IgorStop
func IgorStop() {
	library.Lock()
	defer library.Unlock()
	if library.stop == nil {
		return
	}
	library.stop()
	select {
	case <-library.over:
	case <-time.After(3 * time.Second):
	}
	library.stop = nil
}

// IgorVersion is the version. It stays the caller's no longer than the app runs, and need not be freed.
//
//export IgorVersion
func IgorVersion() *C.char { return version() }

var version = sync.OnceValue(func() *C.char { return C.CString(Version) })

// IgorSaid is what it wrote down last. IgorFree takes it back.
//
//export IgorSaid
func IgorSaid() *C.char {
	said.Lock()
	defer said.Unlock()
	return C.CString(string(said.b))
}

//export IgorFree
func IgorFree(s *C.char) { C.free(unsafe.Pointer(s)) }

var said tail

// tail passes on what is written, and keeps the end of it.
type tail struct {
	sync.Mutex
	b []byte
}

func (t *tail) Write(b []byte) (int, error) {
	t.Lock()
	defer t.Unlock()
	t.b = append(t.b, b...)
	if over := len(t.b) - 32<<10; over > 8<<10 {
		if i := bytes.IndexByte(t.b[over:], '\n'); i >= 0 {
			over += i + 1
		}
		t.b = append(t.b[:0], t.b[over:]...)
	}
	_, _ = os.Stderr.Write(b)
	return len(b), nil
}
