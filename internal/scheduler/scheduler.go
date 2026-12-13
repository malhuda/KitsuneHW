// Package scheduler polls providers on independent goroutines with timeouts and
// exponential backoff. A provider is never polled concurrently with itself.
package scheduler

import (
	"context"
	"sync"
	"time"

	"kitsunehw/internal/domain"
)

// Sink receives every completed poll, including failures.
type Sink func(providerID string, batch domain.SampleBatch, err error, latency time.Duration)

type task struct {
	provider domain.Provider
	interval time.Duration
}

type Scheduler struct {
	sink  Sink
	tasks []task
}

func New(sink Sink) *Scheduler { return &Scheduler{sink: sink} }

func (s *Scheduler) Add(p domain.Provider, interval time.Duration) {
	if interval <= 0 {
		interval = time.Second
	}
	s.tasks = append(s.tasks, task{provider: p, interval: interval})
}

// Run blocks until ctx is cancelled and every worker has exited.
func (s *Scheduler) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for _, t := range s.tasks {
		wg.Add(1)
		go func(t task) {
			defer wg.Done()
			s.worker(ctx, t)
		}(t)
	}
	wg.Wait()
}

func (s *Scheduler) worker(ctx context.Context, t task) {
	// First poll fires immediately so the first snapshot is not delayed.
	timer := time.NewTimer(0)
	defer timer.Stop()
	backoff := time.Duration(0)
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}

		start := time.Now()
		timeout := t.interval * 4
		if timeout < 5*time.Second {
			timeout = 5 * time.Second
		}
		callCtx, cancel := context.WithTimeout(ctx, timeout)
		batch, err := t.provider.Sample(callCtx, nil)
		cancel()
		latency := time.Since(start)
		if s.sink != nil {
			s.sink(t.provider.ID(), batch, err, latency)
		}

		wait := t.interval
		if err != nil || len(batch.Errors) > 0 {
			backoff = min(max(backoff*2, t.interval), 8*t.interval)
			wait = backoff
		} else {
			backoff = 0
		}
		remaining := wait - time.Since(start)
		if remaining < 10*time.Millisecond {
			remaining = 10 * time.Millisecond
		}
		timer.Reset(remaining)
	}
}
