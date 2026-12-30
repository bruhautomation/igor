package linux

import (
	"sync/atomic"
	"testing"
	"time"
)

// One reason that ends must not slow it down while another is there.
func TestBoost(t *testing.T) {
	var fast atomic.Bool
	b := boost(fast.Store, 20*time.Millisecond)
	later := func() bool { time.Sleep(80 * time.Millisecond); return fast.Load() }
	b("finger", false) // nothing to end
	if later() {
		t.Error("fast for no reason")
	}
	b("finger", true)
	b("voice", true)
	b("finger", false)
	if !later() {
		t.Error("slowed down while a bell rang")
	}
	b("voice", false)
	if !fast.Load() {
		t.Error("it did not wait")
	}
	b("finger", true) // again before it slowed down
	if !later() {
		t.Error("the old end counted against a new reason")
	}
	b("finger", false)
	if later() {
		t.Error("still fast")
	}
}
