package main

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Every pretend device starts and stays up: a tablet with all there is, and a speaker with a ring, both as a demo too.
func TestStart(t *testing.T) {
	for _, kind := range []string{"1280x720", "ring12", "1280x720 demo", "ring12 demo"} {
		size, demo := strings.CutSuffix(kind, " demo")
		end := make(chan error, 1)
		ctx, stop := context.WithCancel(t.Context())
		go func() {
			end <- run(ctx, "", "", t.TempDir(), "../../base/models", "127.0.0.1:0", "127.0.0.1:0", "", size, "", "", demo)
		}()
		select {
		case err := <-end:
			t.Fatalf("%s did not start: %v", kind, err)
		case <-time.After(2 * time.Second):
		}
		stop()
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
