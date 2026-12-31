package kin

import "sync"

const (
	least = 3  // pieces to wait for before the first is heard
	most  = 12 // to wait for where the network brings them unevenly
	full  = 30 // that may wait at all
	watch = 100
)

// queue evens out how the network brings the sound. It is asked for a piece whenever one is due, and not before: what
// waits is all there is against the next delay. Where pieces still come too late it waits for more of them from then on.
type queue struct {
	mu            sync.Mutex
	wait          [][]float32
	want          int // pieces to have before it goes on
	flows, over   bool
	low, seen     int // the fewest that waited lately, and since when
	last          []float32
	gaps, dropped int // pieces that were missing, and those that were left out to catch up
}

func newQueue() *queue { return &queue{want: least, low: full} }

func (q *queue) put(f []float32) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.wait = append(q.wait, f)
	if n := len(q.wait) - full; n > 0 {
		q.wait, q.dropped = q.wait[n:], q.dropped+n
	}
}

// waits is how many pieces come before the next one.
func (q *queue) waits() int { q.mu.Lock(); defer q.mu.Unlock(); return max(len(q.wait), q.want) }

// next gives the piece that is due, until it answers false.
func (q *queue) next(out []float32) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	clear(out)
	if q.over {
		return false
	}
	if !q.flows {
		if len(q.wait) < q.want {
			return true
		}
		q.flows, q.low, q.seen = true, full, 0
	}
	if len(q.wait) == 0 { // the last one fades, which is less of a hole than silence
		q.flows, q.gaps, q.want = false, q.gaps+1, min(q.want+2, most)
		for i := range min(len(q.last), len(out)) {
			out[i] = q.last[len(q.last)-1-i] * .7 * (1 - float32(i)/float32(len(out)))
		}
		q.last = nil
		return true
	}
	q.low = min(q.low, len(q.wait))
	if q.seen++; q.seen >= watch {
		// More than was needed for two seconds only makes the voice late. One is left out where nobody speaks.
		need := max(2, q.want-4) // it came later than that once, and will again
		if q.low > need && faint(q.wait[0]) && len(q.wait) > 1 {
			q.wait, q.dropped = q.wait[1:], q.dropped+1
			q.low--
		}
		if q.low <= need || q.seen > 2*watch {
			q.low, q.seen = full, 0
		}
	}
	q.last = q.wait[0]
	copy(out, q.last)
	q.wait = q.wait[1:]
	return true
}

func faint(f []float32) bool {
	for _, v := range f {
		if v > 60 || v < -60 {
			return false
		}
	}
	return true
}

func (q *queue) counts() (gaps, dropped int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.gaps, q.dropped
}

// Close ends it.
func (q *queue) Close() { q.mu.Lock(); q.over = true; q.mu.Unlock() }
