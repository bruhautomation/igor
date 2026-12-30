package sendspin

import (
	"log/slog"
	"math"
	"sync"
	"time"

	"github.com/bruhautomation/openigor/internal/hw"
)

// No two devices' sound cards run equally fast. So with every piece it is measured how far what is heard is
// from what the server's clock asks for, and when the average of that leaves the band, one sample is played
// twice or left out per piece until it is back in the middle. One is 21 µs long and is not heard.
const (
	gain = .02           // of the average, for each piece: about a second
	band = hw.Rate / 500 // 2 ms
	near = hw.Rate / 5000
	snap = hw.Rate / 100 // 10 ms: put right at once, as at the start
	gap  = 1000          // µs between two chunks that no longer is rounding
)

// chunk is sound with the moment, by the server's clock, that its first sample is for.
type chunk struct {
	at   int64
	pcm  []int16
	used int // samples of each channel already played
}

func (c *chunk) time() int64 { return c.at + int64(c.used)*1e6/hw.Rate }

// queue holds what is to be played, and gives it out for the moment it is for.
type queue struct {
	mu     sync.Mutex
	clock  *clock // nil while nothing plays
	list   []chunk
	delay  int64 // µs that this device plays later than asked
	placed bool  // the first of list goes on where the last piece ended
	drift  float64
	fixing bool

	// for the log: samples put in or left out, too late, and the most the average was off
	fixed, late int
	worst       float64
}

// open and close begin and end the giving out; clear drops what waits.
func (q *queue) open(c *clock) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.clock != c {
		q.clock, q.list, q.placed, q.fixed, q.late, q.worst = c, nil, false, 0, 0, 0
	}
}

func (q *queue) close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.clock != nil {
		slog.Info("The music from Music Assistant ended", "off_ms", ms(q.drift), "at_most", ms(q.worst), "corrected", q.fixed, "too_late", q.late)
	}
	q.clock, q.list, q.placed = nil, nil, false
}

func ms(samples float64) float64 { return math.Round(samples*1e5/hw.Rate) / 100 }

func (q *queue) clear() { q.mu.Lock(); q.list, q.placed = nil, false; q.mu.Unlock() }

func (q *queue) later(d time.Duration) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if v := d.Microseconds(); v != q.delay {
		q.delay, q.placed = v, false
	}
}

func (q *queue) add(at int64, pcm []int16) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.clock != nil && len(pcm) > 1 {
		q.list = append(q.list, chunk{at: at, pcm: pcm})
	}
}

// held is how much waits.
func (q *queue) held() time.Duration {
	q.mu.Lock()
	defer q.mu.Unlock()
	n := 0
	for i := range q.list {
		n += len(q.list[i].pcm)/2 - q.list[i].used
	}
	return time.Duration(n) * time.Second / hw.Rate
}

// Fill gives what is to be heard from the moment at on, and says whether music plays at all: between two
// pieces of it there may be silence.
func (q *queue) Fill(buf []int16, at time.Time) bool {
	clear(buf)
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.clock == nil {
		return false
	}
	if !q.clock.known() {
		return true
	}
	want := q.clock.server(at) - q.delay
	i, n := 0, len(buf)/2
	if len(q.list) > 0 && q.placed && q.clock.fresh() {
		c := &q.list[0]
		off := float64(c.time()-want) * hw.Rate / 1e6
		q.drift += (off - q.drift) * gain
		q.worst = max(q.worst, math.Abs(q.drift))
		if math.Abs(q.drift) > band {
			q.fixing = true
		} else if math.Abs(q.drift) < near {
			q.fixing = false
		}
		switch {
		case math.Abs(q.drift) > snap:
			q.placed = false
		case q.fixing && q.drift > 0: // too early: one sample twice
			copy(buf, c.pcm[2*c.used:2*c.used+2])
			i, q.drift, q.fixed = 1, q.drift-1, q.fixed+1
		case q.fixing:
			c.used++
			q.drift, q.fixed = q.drift+1, q.fixed+1
			q.next()
		}
	}
	for i < n && len(q.list) > 0 {
		c := &q.list[0]
		if !q.placed {
			off := int(math.Round(float64(c.time()-want)*hw.Rate/1e6)) - i
			if off >= n-i {
				break
			}
			if off < 0 {
				left := len(c.pcm)/2 - c.used
				c.used += min(-off, left)
				q.late += min(-off, left)
				if -off >= left {
					q.next()
					q.placed = false
					continue
				}
			} else {
				i += off
			}
			q.placed, q.drift, q.fixing = true, 0, false
		}
		k := copy(buf[2*i:], c.pcm[2*c.used:]) / 2
		i += k
		c.used += k
		q.next()
	}
	if len(q.list) == 0 {
		q.placed = false
	}
	return true
}

// next goes on to the following chunk when the first is used up. One that does not begin where the last
// ended is placed anew.
func (q *queue) next() {
	c := &q.list[0]
	if 2*c.used < len(c.pcm) {
		return
	}
	end := c.time()
	c.pcm = nil
	q.list = q.list[1:]
	if len(q.list) > 0 {
		if d := q.list[0].at - end; d > gap || d < -gap {
			q.placed = false
		}
	}
}
