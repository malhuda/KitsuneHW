package domain

import (
	"testing"
	"time"
)

func TestCounterRateFirstSampleUnavailable(t *testing.T) {
	var c CounterState
	now := time.Unix(0, 0)
	if _, ok := c.Rate(100, now); ok {
		t.Fatal("first sample must not produce a rate")
	}
	v, ok := c.Rate(200, now.Add(time.Second))
	if !ok || v != 100 {
		t.Fatalf("got %v ok=%v, want 100 true", v, ok)
	}
}

func TestCounterRateResetIsDropped(t *testing.T) {
	var c CounterState
	now := time.Unix(0, 0)
	c.Rate(1000, now)
	if _, ok := c.Rate(10, now.Add(time.Second)); ok {
		t.Fatal("counter reset must not produce a negative rate")
	}
	// After a reset the next delta is measured from the reset value.
	v, ok := c.Rate(60, now.Add(2*time.Second))
	if !ok || v != 50 {
		t.Fatalf("got %v ok=%v, want 50 true", v, ok)
	}
}

func TestCounter32Wrap(t *testing.T) {
	var c Counter32
	now := time.Unix(0, 0)
	c.Rate(0xFFFFFF00, now)
	v, ok := c.Rate(0x00000100, now.Add(time.Second))
	if !ok || v != 512 {
		t.Fatalf("wrap delta got %v ok=%v, want 512 true", v, ok)
	}
}
