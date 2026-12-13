// Package mock is a deterministic fake provider. It is used only by tests and
// explicit demo mode; it must never be wired into a production build silently.
package mock

import (
	"context"
	"math"
	"time"

	"kitsunehw/internal/domain"
)

type Provider struct {
	seq  uint64
	tick int
}

func New() *Provider { return &Provider{} }

func (p *Provider) ID() string   { return "mock" }
func (p *Provider) Close() error { return nil }

func (p *Provider) Capabilities(ctx context.Context) ([]domain.Capability, error) {
	return []domain.Capability{{ID: "mock.all", Status: domain.StatusOK, Reason: "demo fixture"}}, nil
}

func (p *Provider) Discover(ctx context.Context) (domain.DiscoveryResult, error) {
	return domain.DiscoveryResult{
		Devices: []domain.Device{
			{ID: "mock:cpu:0", Category: "cpu", DisplayName: "Demo CPU 4C/8T", Properties: map[string]string{"vendor": "Demo", "logicalProcessors": "8"}},
			{ID: "mock:mem:0", Category: "memory", DisplayName: "Demo Memory", Properties: map[string]string{"totalBytes": "17179869184"}},
		},
		Sensors: []domain.Sensor{
			{ID: "mock:cpu:0/load.total", DeviceID: "mock:cpu:0", MetricKey: "load", Channel: "total", Name: "CPU Total Load", Unit: "%", Source: "mock"},
			{ID: "mock:cpu:0/temp.package", DeviceID: "mock:cpu:0", MetricKey: "temp", Channel: "package", Name: "CPU Package Temp", Unit: "C", Source: "mock"},
			{ID: "mock:mem:0/used.percent", DeviceID: "mock:mem:0", MetricKey: "used", Channel: "percent", Name: "Memory Used", Unit: "%", Source: "mock"},
		},
		Capabilities: []domain.Capability{{ID: "mock.all", Status: domain.StatusOK}},
	}, nil
}

func (p *Provider) Sample(ctx context.Context, ids []string) (domain.SampleBatch, error) {
	p.seq++
	p.tick++
	now := time.Now().UTC()
	t := float64(p.tick)
	readings := []domain.Reading{
		{SensorID: "mock:cpu:0/load.total", Value: domain.Float(50 + 40*math.Sin(t/5)), Unit: "%", Status: domain.StatusOK, Source: "mock", Timestamp: now, Sequence: p.seq},
		{SensorID: "mock:cpu:0/temp.package", Value: domain.Float(45 + 10*math.Sin(t/9)), Unit: "C", Status: domain.StatusOK, Source: "mock", Timestamp: now, Sequence: p.seq},
		{SensorID: "mock:mem:0/used.percent", Value: domain.Float(60 + 5*math.Cos(t/7)), Unit: "%", Status: domain.StatusOK, Source: "mock", Timestamp: now, Sequence: p.seq},
	}
	if len(ids) == 0 {
		return domain.SampleBatch{Readings: readings}, nil
	}
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	var filtered []domain.Reading
	for _, r := range readings {
		if set[r.SensorID] {
			filtered = append(filtered, r)
		}
	}
	return domain.SampleBatch{Readings: filtered}, nil
}
