// Package stats keeps session statistics (arithmetic sample mean, min, max).
package stats

import "math"

// Stats accumulates valid samples only. Invalid or unavailable readings must
// never be added by callers.
type Stats struct {
	Min   float64 `json:"min"`
	Max   float64 `json:"max"`
	Sum   float64 `json:"sum"`
	Count int64   `json:"count"`
}

func (s *Stats) Add(v float64) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return
	}
	if s.Count == 0 || v < s.Min {
		s.Min = v
	}
	if s.Count == 0 || v > s.Max {
		s.Max = v
	}
	s.Sum += v
	s.Count++
}

// Mean is the arithmetic sample mean of the current reset epoch. ok is false
// when no samples were collected.
func (s *Stats) Mean() (float64, bool) {
	if s.Count == 0 {
		return 0, false
	}
	return s.Sum / float64(s.Count), true
}

func (s *Stats) Reset() { *s = Stats{} }
