//go:build windows

package windows

import (
	"context"
	"testing"
)

// TestGPULiveSmoke exercises the real PDH query when a GPU is present and
// skips quietly on machines without one. Not an assertion on values: the
// parsers and aggregation are covered by the unit tests in gpu_pdh_test.go.
func TestGPULiveSmoke(t *testing.T) {
	p := New()
	defer p.Close()
	dev, err := p.Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	hasGPU := false
	for _, s := range dev.Sensors {
		if len(s.ID) > 8 && s.ID[:8] == "win:gpu:" {
			hasGPU = true
			break
		}
	}
	if !hasGPU {
		t.Skip("no GPU sensors declared on this machine")
	}
	// First sample is the rate baseline; values are valid from the second.
	for i := 0; i < 2; i++ {
		batch, err := p.Sample(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range batch.Readings {
			if len(r.SensorID) > 8 && r.SensorID[:8] == "win:gpu:" && r.Status != "ok" {
				t.Fatalf("%s: unexpected status %v: %s", r.SensorID, r.Status, r.Reason)
			}
		}
	}
}
