package domain

import "time"

// Counter32 is CounterState for 32-bit counters that wrap. It relies on
// unsigned arithmetic: next-prev is correct across a single wrap.
type Counter32 struct {
	prev   uint32
	prevAt time.Time
	primed bool
}

func (c *Counter32) Rate(next uint32, at time.Time) (float64, bool) {
	if !c.primed {
		c.prev, c.prevAt, c.primed = next, at, true
		return 0, false
	}
	elapsed := at.Sub(c.prevAt).Seconds()
	prev := c.prev
	c.prev, c.prevAt = next, at
	if elapsed <= 0 {
		return 0, false
	}
	return float64(next-prev) / elapsed, true
}
