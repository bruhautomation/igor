package sendspin

import (
	"sync/atomic"
	"time"

	ssync "github.com/Sendspin/sendspin-go/pkg/sync"
)

// The device's own time here is what the wall clock said when the program began, plus the time since. The
// wall clock itself is set later on a device without a battery, and music timed before that would be decades
// away after it.
var began = time.Now()

func micros(t time.Time) int64 { return began.UnixMicro() + t.Sub(began).Microseconds() }

// clock is what is known of the server's.
type clock struct {
	filter *ssync.TimeFilter
	last   atomic.Int64 // when it was asked last, in micros
}

func newClock() *clock {
	return &clock{filter: ssync.NewTimeFilter(ssync.DefaultTimeFilterConfig())}
}

// round takes one answer: asked at t1 and here again at t4, by the server's clock received at t2 and
// answered at t3.
func (c *clock) round(t1, t2, t3, t4 int64) {
	c.filter.Update(((t2-t1)+(t3-t4))/2, max((t4-t1)-(t3-t2), 2)/2, t4)
	c.last.Store(t4)
}

func (c *clock) known() bool { return c.last.Load() != 0 }

// fresh says whether it is worth correcting by: the estimate wanders when nobody answers for long.
func (c *clock) fresh() bool {
	return micros(time.Now())-c.last.Load() < int64(3*syncEvery/time.Microsecond)
}

// server is the server's time at t.
func (c *clock) server(t time.Time) int64 { return c.filter.ComputeServerTime(micros(t)) }
