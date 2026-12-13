// Package registry holds the active providers and aggregates discovery.
package registry

import (
	"context"
	"fmt"
	"sync"
	"time"

	"kitsunehw/internal/domain"
)

type Registry struct {
	mu        sync.RWMutex
	providers []domain.Provider
	caps      []domain.Capability
}

func New() *Registry { return &Registry{} }

func (r *Registry) Add(p domain.Provider) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.providers {
		if existing.ID() == p.ID() {
			return
		}
	}
	r.providers = append(r.providers, p)
}

func (r *Registry) Providers() []domain.Provider {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]domain.Provider(nil), r.providers...)
}

func (r *Registry) Capabilities(ctx context.Context) []domain.Capability {
	var out []domain.Capability
	for _, p := range r.Providers() {
		c, err := p.Capabilities(ctx)
		if err != nil {
			out = append(out, domain.Capability{ID: p.ID(), Status: domain.StatusError, Reason: err.Error()})
			continue
		}
		out = append(out, c...)
	}
	r.mu.Lock()
	r.caps = out
	r.mu.Unlock()
	return out
}

// DiscoverAll runs every provider discovery concurrently. A failing provider is
// reported in Errors and does not block the others.
func (r *Registry) DiscoverAll(ctx context.Context, timeout time.Duration) domain.DiscoveryResult {
	providers := r.Providers()
	var (
		wg  sync.WaitGroup
		mu  sync.Mutex
		all domain.DiscoveryResult
	)
	for _, p := range providers {
		wg.Add(1)
		go func(p domain.Provider) {
			defer wg.Done()
			callCtx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			res, err := p.Discover(callCtx)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				all.Errors = append(all.Errors, fmt.Sprintf("%s: %v", p.ID(), err))
			}
			all.Devices = append(all.Devices, res.Devices...)
			all.Sensors = append(all.Sensors, res.Sensors...)
			all.Capabilities = append(all.Capabilities, res.Capabilities...)
			all.Errors = append(all.Errors, res.Errors...)
		}(p)
	}
	wg.Wait()
	return all
}
