package main

import (
	"syscall"
	"testing"
	"time"
)

// Every pretend device starts and stays up: a tablet with all there is, and a speaker with a ring.
func TestStart(t *testing.T) {
	for _, kind := range []string{"1280x720", "ring12"} {
		end := make(chan error, 1)
		go func() {
			end <- run("", "", t.TempDir(), "../../base/models", "127.0.0.1:0", "127.0.0.1:0", "", kind, "", "")
		}()
		select {
		case err := <-end:
			t.Fatalf("%s did not start: %v", kind, err)
		case <-time.After(2 * time.Second):
		}
		_ = syscall.Kill(syscall.Getpid(), syscall.SIGTERM)
		select {
		case err := <-end:
			if err != nil {
				t.Errorf("%s ended with %v", kind, err)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("%s does not end", kind)
		}
	}
}
