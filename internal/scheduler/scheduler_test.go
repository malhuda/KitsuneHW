package scheduler

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"kitsunehw/internal/domain"
)

type flakyProvider struct {
	calls atomic.Int32
	fail  bool
}

func (f *flakyProvider) ID() string   { return "flaky" }
func (f *flakyProvider) Close() error { return nil }
func (f *flakyProvider) Discover(ctx context.Context) (domain.DiscoveryResult, error) {
	return domain.DiscoveryResult{}, nil
}
func (f *flakyProvider) Capabilities(ctx context.Context) ([]domain.Capability, error) {
	return nil, nil
}
func (f *flakyProvider) Sample(ctx context.Context, ids []string) (domain.SampleBatch, error) {
	f.calls.Add(1)
	if f.fail {
		return domain.SampleBatch{}, context.DeadlineExceeded
	}
	return domain.SampleBatch{}, nil
}

func TestSchedulerStopsOnCancel(t *testing.T) {
	p := &flakyProvider{}
	var polls atomic.Int32
	s := New(func(string, domain.SampleBatch, error, time.Duration) { polls.Add(1) })
	s.Add(p, 10*time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()

	time.Sleep(60 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("scheduler did not exit on cancel")
	}
	if polls.Load() == 0 {
		t.Fatal("scheduler never polled")
	}
}

func TestSchedulerBacksOffOnError(t *testing.T) {
	p := &flakyProvider{fail: true}
	s := New(func(string, domain.SampleBatch, error, time.Duration) {})
	s.Add(p, 10*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	s.Run(ctx)
	// With backoff capped at 8*interval, 200ms yields far fewer than 20 polls.
	if n := p.calls.Load(); n > 12 {
		t.Fatalf("backoff not applied: %d calls in 200ms", n)
	}
}

func TestSchedulerNoOverlap(t *testing.T) {
	var inFlight, maxInFlight atomic.Int32
	slow := &slowProvider{inFlight: &inFlight, max: &maxInFlight}
	s := New(func(string, domain.SampleBatch, error, time.Duration) {})
	s.Add(slow, 20*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	s.Run(ctx)
	if maxInFlight.Load() > 1 {
		t.Fatalf("provider polled concurrently: %d", maxInFlight.Load())
	}
}

type slowProvider struct {
	inFlight *atomic.Int32
	max      *atomic.Int32
}

func (s *slowProvider) ID() string   { return "slow" }
func (s *slowProvider) Close() error { return nil }
func (s *slowProvider) Discover(ctx context.Context) (domain.DiscoveryResult, error) {
	return domain.DiscoveryResult{}, nil
}
func (s *slowProvider) Capabilities(ctx context.Context) ([]domain.Capability, error) {
	return nil, nil
}
func (s *slowProvider) Sample(ctx context.Context, ids []string) (domain.SampleBatch, error) {
	n := s.inFlight.Add(1)
	if n > s.max.Load() {
		s.max.Store(n)
	}
	time.Sleep(30 * time.Millisecond)
	s.inFlight.Add(-1)
	return domain.SampleBatch{}, nil
}
