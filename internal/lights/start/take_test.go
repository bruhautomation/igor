//go:build linux

package start

import (
	"fmt"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

func TestTake(t *testing.T) {
	at := fmt.Sprintf("@igor-ring-test-%d", os.Getpid())
	began := time.Now()
	take(at)
	if time.Since(began) > 200*time.Millisecond {
		t.Error("it waits for nobody")
	}
	taken, let, err := give(at)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := give(at); err == nil {
		t.Error("two may draw at a time")
	}
	var draws atomic.Bool
	draws.Store(true)
	go func() {
		<-taken
		time.Sleep(50 * time.Millisecond) // the last picture
		draws.Store(false)
		let()
	}()
	take(at)
	if draws.Load() {
		t.Error("it was taken while the other one still drew")
	}
	if _, let, err := give(at); err != nil {
		t.Error("it cannot be given again:", err)
	} else {
		let()
	}
}
