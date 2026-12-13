//go:build darwin

// Package darwin collects macOS inventory and live metrics from sysctl only:
// documented kernel interfaces, no IOKit, no private APIs, no elevation.
package darwin

import (
	"context"
	"errors"
	"runtime"
	"strconv"
	"sync"
	"syscall"
	"time"

	"kitsunehw/internal/domain"
)

const id = "darwin"

type Provider struct {
	mu         sync.Mutex
	discovered bool
	devices    []domain.Device
	sensors    []domain.Sensor
	caps       []domain.Capability
	seq        uint64
	cpuPrev    cpuTicks
	cpuPrimed  bool
}

func New() *Provider { return &Provider{} }

func (p *Provider) ID() string   { return id }
func (p *Provider) Close() error { return nil }

func (p *Provider) Capabilities(ctx context.Context) ([]domain.Capability, error) {
	p.ensureDiscovered()
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]domain.Capability(nil), p.caps...), nil
}

func (p *Provider) ensureDiscovered() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.discovered {
		return
	}
	p.discovered = true
	p.devices, p.sensors, p.caps = nil, nil, nil
	p.discoverLocked()
}

func (p *Provider) Discover(ctx context.Context) (domain.DiscoveryResult, error) {
	p.ensureDiscovered()
	p.mu.Lock()
	defer p.mu.Unlock()
	return domain.DiscoveryResult{
		Devices:      append([]domain.Device(nil), p.devices...),
		Sensors:      append([]domain.Sensor(nil), p.sensors...),
		Capabilities: append([]domain.Capability(nil), p.caps...),
	}, nil
}

func (p *Provider) addDevice(d domain.Device) {
	p.devices = append(p.devices, d)
}

func (p *Provider) addSensor(s domain.Sensor) {
	p.sensors = append(p.sensors, s)
}

func (p *Provider) discoverLocked() {
	p.discoverCPU()
	p.discoverMemory()
	p.discoverUptime()
}

func (p *Provider) discoverCPU() {
	props := map[string]string{
		"architecture":      runtime.GOARCH,
		"logicalProcessors": strconv.Itoa(runtime.NumCPU()),
	}
	for key, node := range map[string]string{
		"model":           "machdep.cpu.brand_string",
		"modelIdentifier": "hw.model",
		"machine":         "hw.machine",
	} {
		if v, err := sysctlString(node); err == nil && v != "" {
			props[key] = v
		}
	}
	if v, err := sysctlUint("hw.physicalcpu"); err == nil && v > 0 {
		props["physicalProcessors"] = strconv.FormatUint(v, 10)
	}
	name := props["model"]
	if name == "" {
		name = props["modelIdentifier"]
	}
	if name == "" {
		name = "CPU"
	}
	p.addDevice(domain.Device{ID: "darwin:cpu:0", Category: "cpu", DisplayName: name, Properties: props})
	p.caps = append(p.caps, domain.Capability{ID: "inventory.cpu", Status: domain.StatusOK})

	if _, err := readCPTime(); err != nil {
		p.caps = append(p.caps, domain.Capability{ID: "sensors.cpu.load", Status: domain.StatusUnsupported, Reason: err.Error()})
		return
	}
	p.addSensor(domain.Sensor{
		ID: "darwin:cpu:0/load.total", DeviceID: "darwin:cpu:0", MetricKey: "load", Channel: "total",
		Name: "CPU Total Load", Unit: "%", Source: "kern.cp_time",
	})
	// Aggregate only: per-core tick counters need Mach host_processor_info, which
	// is out of scope here.
	p.caps = append(p.caps, domain.Capability{ID: "sensors.cpu.load", Status: domain.StatusOK, Reason: "aggregate via kern.cp_time"})
}

func (p *Provider) discoverMemory() {
	props := map[string]string{}
	if total, err := sysctlUint("hw.memsize"); err == nil {
		props["totalBytes"] = strconv.FormatUint(total, 10)
	}
	p.addDevice(domain.Device{ID: "darwin:mem:0", Category: "memory", DisplayName: "Physical Memory", Properties: props})
	if _, err := readMemory(); err != nil {
		p.caps = append(p.caps, domain.Capability{ID: "sensors.memory", Status: domain.StatusUnsupported, Reason: err.Error()})
		return
	}
	p.addSensor(domain.Sensor{ID: "darwin:mem:0/used.percent", DeviceID: "darwin:mem:0", MetricKey: "used", Channel: "percent", Name: "Memory Used", Unit: "%", Source: "sysctl vm.page_*"})
	p.addSensor(domain.Sensor{ID: "darwin:mem:0/available.bytes", DeviceID: "darwin:mem:0", MetricKey: "available", Channel: "bytes", Name: "Memory Available", Unit: "B", Source: "sysctl vm.page_*"})
	p.caps = append(p.caps, domain.Capability{ID: "sensors.memory", Status: domain.StatusOK, Reason: "vm.page_free/inactive/speculative_count"})
}

func (p *Provider) discoverUptime() {
	if _, err := uptimeSeconds(time.Now()); err != nil {
		p.caps = append(p.caps, domain.Capability{ID: "sensors.uptime", Status: domain.StatusUnsupported, Reason: err.Error()})
		return
	}
	p.addSensor(domain.Sensor{
		ID: "darwin:system:0/uptime.seconds", DeviceID: "darwin:system:0", MetricKey: "uptime",
		Name: "Uptime", Unit: "s", Source: "kern.boottime",
	})
	p.caps = append(p.caps, domain.Capability{ID: "sensors.uptime", Status: domain.StatusOK})
}

func (p *Provider) Sample(ctx context.Context, ids []string) (domain.SampleBatch, error) {
	p.ensureDiscovered()
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now().UTC()
	p.seq++
	var batch domain.SampleBatch

	emit := func(sensorID, unit, source string, value *float64, status domain.Status, reason string) {
		if len(ids) > 0 && !contains(ids, sensorID) {
			return
		}
		batch.Readings = append(batch.Readings, domain.Reading{
			SensorID: sensorID, Value: value, Unit: unit, Status: status,
			Source: source, Timestamp: now, Sequence: p.seq, Reason: reason,
		})
	}

	cur, err := readCPTime()
	switch {
	case err != nil:
		status, reason := domain.StatusError, err.Error()
		if errors.Is(err, errCPTimeAbsent) || errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ENOTSUP) {
			status, reason = domain.StatusUnsupported, errCPTimeAbsent.Error()
		} else {
			batch.Errors = append(batch.Errors, "cpu: "+err.Error())
		}
		emit("darwin:cpu:0/load.total", "%", "kern.cp_time", nil, status, reason)
	case !p.cpuPrimed:
		p.cpuPrev, p.cpuPrimed = cur, true
		emit("darwin:cpu:0/load.total", "%", "kern.cp_time", nil, domain.StatusUnavailable, "baseline pending")
	default:
		load, ok := loadPercent(p.cpuPrev, cur)
		p.cpuPrev = cur
		if !ok {
			emit("darwin:cpu:0/load.total", "%", "kern.cp_time", nil, domain.StatusUnavailable, "baseline pending")
			break
		}
		emit("darwin:cpu:0/load.total", "%", "kern.cp_time", domain.Float(load), domain.StatusOK, "")
	}

	if mem, memErr := readMemory(); memErr != nil {
		batch.Errors = append(batch.Errors, "memory: "+memErr.Error())
		emit("darwin:mem:0/used.percent", "%", "sysctl vm.page_*", nil, domain.StatusError, memErr.Error())
		emit("darwin:mem:0/available.bytes", "B", "sysctl vm.page_*", nil, domain.StatusError, memErr.Error())
	} else {
		emit("darwin:mem:0/used.percent", "%", "sysctl vm.page_*", domain.Float(usedPercent(mem)), domain.StatusOK, "")
		emit("darwin:mem:0/available.bytes", "B", "sysctl vm.page_*", domain.Float(float64(mem.AvailableBytes)), domain.StatusOK, "")
	}

	if up, upErr := uptimeSeconds(now); upErr != nil {
		emit("darwin:system:0/uptime.seconds", "s", "kern.boottime", nil, domain.StatusError, upErr.Error())
	} else {
		emit("darwin:system:0/uptime.seconds", "s", "kern.boottime", domain.Float(float64(up)), domain.StatusOK, "")
	}
	return batch, nil
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}
