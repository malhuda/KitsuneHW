package domain

import "time"

// CounterState turns monotonic 64-bit counters into per-second rates.
// A counter going backwards means reset or wrap: the sample is dropped instead
// of producing a bogus spike.
type CounterState struct {
	prev   uint64
	prevAt time.Time
	primed bool
}

// Rate returns the rate for the next counter value. ok is false on the first
// observation, non-positive elapsed time, or a counter reset.
func (c *CounterState) Rate(next uint64, at time.Time) (float64, bool) {
	if !c.primed {
		c.prev, c.prevAt, c.primed = next, at, true
		return 0, false
	}
	elapsed := at.Sub(c.prevAt).Seconds()
	prev := c.prev
	c.prev, c.prevAt = next, at
	if next < prev || elapsed <= 0 {
		return 0, false
	}
	return float64(next-prev) / elapsed, true
}
