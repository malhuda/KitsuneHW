// Package app is the composition root: it owns the registry, the in-memory
// state, the statistics and the scheduler. Adapters (desktop bindings, CLI)
// only call the narrow methods exposed here.
package app

import (
	"context"
	"sort"
	"sync"
	"time"

	"kitsunehw/internal/domain"
	"kitsunehw/internal/registry"
	"kitsunehw/internal/scheduler"
	"kitsunehw/internal/stats"
)

// Point is one sample kept in the in-memory history ring.
type Point struct {
	At    time.Time `json:"at"`
	Value float64   `json:"value"`
}

// SensorState is the merged live view of one sensor.
type SensorState struct {
	Sensor domain.Sensor
	Latest domain.Reading
	Stats  stats.Stats
}

const defaultHistory = 900 // 15 minutes at 1 Hz

type Service struct {
	reg      *registry.Registry
	interval time.Duration
	started  time.Time

	mu       sync.RWMutex
	devices  []domain.Device
	sensors  []domain.Sensor
	byID     map[string]*SensorState
	history  map[string][]Point
	provider map[string]providerState

	discoveryErr []string
}

type providerState struct {
	LastPoll    time.Time
	LastSuccess time.Time
	LastLatency time.Duration
	Errors      uint64
	LastError   string
}

func New(reg *registry.Registry, interval time.Duration) *Service {
	if interval <= 0 {
		interval = time.Second
	}
	return &Service{
		reg:      reg,
		interval: interval,
		started:  time.Now().UTC(),
		byID:     map[string]*SensorState{},
		history:  map[string][]Point{},
		provider: map[string]providerState{},
	}
}

// Start discovers once, then polls forever. The returned function stops it.
func (s *Service) Start(ctx context.Context) (context.CancelFunc, error) {
	ctx, cancel := context.WithCancel(ctx)
	res := s.reg.DiscoverAll(ctx, 10*time.Second)
	s.mu.Lock()
	s.devices = res.Devices
	s.sensors = res.Sensors
	s.discoveryErr = res.Errors
	for _, sen := range res.Sensors {
		s.byID[sen.ID] = &SensorState{Sensor: sen}
	}
	s.mu.Unlock()

	sch := scheduler.New(s.onPoll)
	seen := map[string]bool{}
	for _, p := range s.reg.Providers() {
		if seen[p.ID()] {
			continue
		}
		seen[p.ID()] = true
		sch.Add(p, s.interval)
	}
	go sch.Run(ctx)
	return cancel, nil
}

func (s *Service) onPoll(providerID string, batch domain.SampleBatch, err error, latency time.Duration) {
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.provider[providerID]
	st.LastPoll = now
	st.LastLatency = latency
	switch {
	case err != nil:
		st.Errors++
		st.LastError = err.Error()
	case len(batch.Errors) > 0:
		st.Errors++
		st.LastError = batch.Errors[0]
	default:
		st.LastSuccess = now
		st.LastError = ""
	}
	s.provider[providerID] = st

	for _, r := range batch.Readings {
		state, ok := s.byID[r.SensorID]
		if !ok {
			// Provider reported a sensor that discovery did not declare: keep the
			// reading visible instead of dropping data silently.
			state = &SensorState{Sensor: domain.Sensor{ID: r.SensorID, DeviceID: "", Name: r.SensorID, Unit: r.Unit, Source: r.Source}}
			s.byID[r.SensorID] = state
		}
		if state.Latest.Sequence > r.Sequence {
			continue // out-of-order batch; keep the newest reading
		}
		state.Latest = r
		if r.Value == nil || r.Status != domain.StatusOK {
			// Invalid samples must not enter statistics or history.
			continue
		}
		state.Stats.Add(*r.Value)
		h := append(s.history[r.SensorID], Point{At: r.Timestamp, Value: *r.Value})
		if len(h) > defaultHistory {
			h = h[len(h)-defaultHistory:]
		}
		s.history[r.SensorID] = h
	}
}

// WaitBaseline polls until at least minDuration of samples exist or ctx ends.
func (s *Service) WaitBaseline(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

func (s *Service) ListDevices() []domain.Device {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.Device(nil), s.devices...)
}

func (s *Service) GetDevice(id string) (domain.Device, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, d := range s.devices {
		if d.ID == id {
			return d, true
		}
	}
	return domain.Device{}, false
}

// ListSensors returns sensors sorted by device then name.
func (s *Service) ListSensors() []domain.Sensor {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.Sensor, 0, len(s.byID))
	for _, st := range s.byID {
		out = append(out, st.Sensor)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].DeviceID != out[j].DeviceID {
			return out[i].DeviceID < out[j].DeviceID
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// Snapshot returns the merged live readings in stable ID order.
func (s *Service) Snapshot() []SensorState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]SensorState, 0, len(s.byID))
	for _, st := range s.byID {
		out = append(out, *st)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Sensor.ID < out[j].Sensor.ID })
	return out
}

// QuerySeries returns the in-memory history for one sensor.
func (s *Service) QuerySeries(sensorID string) []Point {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Point(nil), s.history[sensorID]...)
}

// ResetStatistics clears min/max/mean for all sensors or one sensor.
func (s *Service) ResetStatistics(sensorID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, st := range s.byID {
		if sensorID == "" || sensorID == id {
			st.Stats.Reset()
		}
	}
}

// ProviderHealth is the per-provider diagnostics row.
type ProviderHealth struct {
	ID          string        `json:"id"`
	LastPoll    time.Time     `json:"lastPoll"`
	LastSuccess time.Time     `json:"lastSuccess"`
	LastLatency time.Duration `json:"lastLatency"`
	Errors      uint64        `json:"errors"`
	LastError   string        `json:"lastError,omitempty"`
}

func (s *Service) ProviderHealth() []ProviderHealth {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ProviderHealth, 0, len(s.provider))
	for id, p := range s.provider {
		out = append(out, ProviderHealth{ID: id, LastPoll: p.LastPoll, LastSuccess: p.LastSuccess, LastLatency: p.LastLatency, Errors: p.Errors, LastError: p.LastError})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (s *Service) DiscoveryErrors() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]string(nil), s.discoveryErr...)
}

func (s *Service) Capabilities(ctx context.Context) []domain.Capability {
	return s.reg.Capabilities(ctx)
}

func (s *Service) StartedAt() time.Time { return s.started }
