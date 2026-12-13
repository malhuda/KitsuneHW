package stats

import (
	"math"
	"testing"
)

func TestAddIgnoresNaN(t *testing.T) {
	var s Stats
	s.Add(math.NaN())
	s.Add(math.Inf(1))
	if s.Count != 0 {
		t.Fatalf("invalid values counted: %d", s.Count)
	}
}

func TestMeanAndRange(t *testing.T) {
	var s Stats
	for _, v := range []float64{10, 20, 30} {
		s.Add(v)
	}
	mean, ok := s.Mean()
	if !ok || mean != 20 {
		t.Fatalf("mean %v ok=%v", mean, ok)
	}
	if s.Min != 10 || s.Max != 30 {
		t.Fatalf("min %v max %v", s.Min, s.Max)
	}
}

func TestResetClearsEpoch(t *testing.T) {
	var s Stats
	s.Add(42)
	s.Reset()
	if _, ok := s.Mean(); ok {
		t.Fatal("mean after reset must be unavailable")
	}
}
