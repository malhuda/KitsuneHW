package app

import (
	"context"
	"testing"
	"time"

	"kitsunehw/internal/collector/mock"
	"kitsunehw/internal/domain"
	"kitsunehw/internal/registry"
)

func startTestService(t *testing.T) (*Service, context.CancelFunc) {
	t.Helper()
	reg := registry.New()
	reg.Add(mock.New())
	svc := New(reg, 10*time.Millisecond)
	stop, err := svc.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	return svc, stop
}

func TestSnapshotCollectsValidSamples(t *testing.T) {
	svc, _ := startTestService(t)
	svc.WaitBaseline(context.Background(), 80*time.Millisecond)

	snap := svc.Snapshot()
	if len(snap) != 3 {
		t.Fatalf("expected 3 sensors, got %d", len(snap))
	}
	for _, st := range snap {
		if st.Latest.Value == nil {
			t.Fatalf("%s has no value", st.Sensor.ID)
		}
		if st.Stats.Count == 0 {
			t.Fatalf("%s has empty stats", st.Sensor.ID)
		}
	}
}

func TestResetStatisticsOnlyTouchesTarget(t *testing.T) {
	svc, _ := startTestService(t)
	svc.WaitBaseline(context.Background(), 80*time.Millisecond)

	target := "mock:cpu:0/load.total"
	svc.ResetStatistics(target)
	for _, st := range svc.Snapshot() {
		if st.Sensor.ID == target {
			if st.Stats.Count != 0 {
				t.Fatalf("target not reset: %d", st.Stats.Count)
			}
			continue
		}
		if st.Stats.Count == 0 {
			t.Fatalf("other sensor %s was reset too", st.Sensor.ID)
		}
	}
}

func TestHistoryBounded(t *testing.T) {
	svc, _ := startTestService(t)
	svc.WaitBaseline(context.Background(), 300*time.Millisecond)
	for _, st := range svc.Snapshot() {
		if h := svc.QuerySeries(st.Sensor.ID); len(h) > defaultHistory {
			t.Fatalf("history %s exceeds %d: %d", st.Sensor.ID, defaultHistory, len(h))
		}
	}
}

func TestProviderHealthRecorded(t *testing.T) {
	svc, _ := startTestService(t)
	svc.WaitBaseline(context.Background(), 60*time.Millisecond)
	health := svc.ProviderHealth()
	if len(health) != 1 || health[0].ID != "mock" {
		t.Fatalf("unexpected health: %+v", health)
	}
	if health[0].LastPoll.IsZero() {
		t.Fatal("no poll recorded")
	}
}

var _ domain.Provider = mock.New()
