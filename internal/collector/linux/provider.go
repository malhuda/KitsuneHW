//go:build linux

// Package linux collects Linux hardware inventory and live metrics from procfs
// and sysfs with unprivileged reads only. It never writes kernel controls and
// reports a capability as unavailable/unsupported instead of inventing values.
package linux

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"kitsunehw/internal/domain"
)

const id = "linux"

// readingSource locates one sysfs input file and the divisor that turns its
// kernel unit into the normalized unit the Sensor declares.
type readingSource struct {
	path  string
	scale float64
}

type Provider struct {
	mu         sync.Mutex
	discovered bool
	// root is "" on a live system; tests point it at a fixture tree.
	root string

	devices []domain.Device
	sensors []domain.Sensor
	caps    []domain.Capability

	seq uint64

	cpuPrev   []cpuTimes
	cpuPrimed bool

	coreFreqPaths []string
	coreFallback  []float64
	maxMHz        float64

	mounts []mountPoint
	nics   []string
	rx     map[string]*domain.CounterState
	tx     map[string]*domain.CounterState

	files map[string]readingSource
}

func New() *Provider {
	return &Provider{
		rx:    map[string]*domain.CounterState{},
		tx:    map[string]*domain.CounterState{},
		files: map[string]readingSource{},
	}
}

func (p *Provider) ID() string   { return id }
func (p *Provider) Close() error { return nil }

func (p *Provider) path(rel string) string { return p.root + rel }

func (p *Provider) read(rel string) (string, error) {
	b, err := os.ReadFile(p.path(rel))
	return string(b), err
}

func (p *Provider) readTrim(rel string) string {
	s, err := p.read(rel)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(s)
}

func (p *Provider) readTrimErr(rel string) (string, error) {
	s, err := p.read(rel)
	return strings.TrimSpace(s), err
}

func (p *Provider) readUint(rel string) (uint64, error) {
	s, err := p.readTrimErr(rel)
	if err != nil {
		return 0, err
	}
	return parseUint(s)
}

func (p *Provider) counter(m map[string]*domain.CounterState, key string) *domain.CounterState {
	c, ok := m[key]
	if !ok {
		c = &domain.CounterState{}
		m[key] = c
	}
	return c
}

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

func (p *Provider) addDevice(d domain.Device) { p.devices = append(p.devices, d) }

func (p *Provider) addSensor(s domain.Sensor) { p.sensors = append(p.sensors, s) }

func (p *Provider) addCap(capID string, status domain.Status, reason string) {
	if status == domain.StatusOK {
		reason = ""
	}
	p.caps = append(p.caps, domain.Capability{ID: capID, Status: status, Reason: reason})
}

func statusForErr(err error) (domain.Status, string) {
	switch {
	case os.IsNotExist(err):
		return domain.StatusUnavailable, "not present"
	case os.IsPermission(err):
		return domain.StatusPermissionDenied, "permission denied"
	default:
		return domain.StatusError, strings.TrimSpace(err.Error())
	}
}

// reading is the per-sensor outcome gathered before the single emit pass.
type reading struct {
	value  *float64
	status domain.Status
	reason string
}

func (p *Provider) Sample(ctx context.Context, ids []string) (domain.SampleBatch, error) {
	p.ensureDiscovered()
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now().UTC()
	p.seq++

	out := map[string]reading{}
	set := func(sensorID string, v float64) {
		val := v
		out[sensorID] = reading{value: &val, status: domain.StatusOK}
	}
	fail := func(sensorID string, status domain.Status, reason string) {
		out[sensorID] = reading{status: status, reason: reason}
	}

	// CPU load: percentage needs two observations. The first sample primes the
	// counters and stays unavailable, never a fake 0%.
	if data, err := p.read("/proc/stat"); err != nil {
		status, reason := statusForErr(err)
		for _, sen := range p.sensors {
			if sen.DeviceID == "linux:cpu:0" && sen.MetricKey == "load" {
				fail(sen.ID, status, "/proc/stat: "+reason)
			}
		}
	} else if agg, cores, err := parseCPUStat(data); err != nil {
		for _, sen := range p.sensors {
			if sen.DeviceID == "linux:cpu:0" && sen.MetricKey == "load" {
				fail(sen.ID, domain.StatusError, err.Error())
			}
		}
	} else {
		// Capture pre-prime state: cpuLoads sets the flag on the first call.
		hadBaseline := p.cpuPrimed
		loads := p.cpuLoads(agg, cores)
		for _, sen := range p.sensors {
			if sen.DeviceID != "linux:cpu:0" || sen.MetricKey != "load" {
				continue
			}
			if v, ok := loads[sen.ID]; ok {
				set(sen.ID, v)
			} else if hadBaseline {
				fail(sen.ID, domain.StatusUnavailable, "counter reset or no elapsed time")
			} else {
				fail(sen.ID, domain.StatusUnavailable, "baseline pending")
			}
		}
	}

	// CPU clocks from cpufreq, with a /proc/cpuinfo fallback.
	for i, path := range p.coreFreqPaths {
		sensorID := fmt.Sprintf("linux:cpu:0/clock.core%d", i)
		if mhz, ok := p.clockMHz(path, i); ok {
			set(sensorID, mhz)
		} else {
			fail(sensorID, domain.StatusUnavailable, "frequency not exposed")
		}
	}
	if p.maxMHz > 0 {
		set("linux:cpu:0/clock.max", p.maxMHz)
	}

	if data, err := p.read("/proc/meminfo"); err != nil {
		status, reason := statusForErr(err)
		fail("linux:mem:0/used.percent", status, reason)
		fail("linux:mem:0/available.bytes", status, reason)
	} else if mem := parseMemInfo(data); mem["MemTotal"] == 0 {
		fail("linux:mem:0/used.percent", domain.StatusError, "MemTotal missing from /proc/meminfo")
		fail("linux:mem:0/available.bytes", domain.StatusError, "MemTotal missing from /proc/meminfo")
	} else {
		total := float64(mem["MemTotal"]) * 1024
		avail := mem["MemAvailable"]
		if avail == 0 {
			// MemAvailable exists since Linux 3.14; older kernels only have MemFree.
			avail = mem["MemFree"]
		}
		set("linux:mem:0/used.percent", clamp((1-float64(avail)*1024/total)*100, 0, 100))
		set("linux:mem:0/available.bytes", float64(avail)*1024)
	}

	if data, err := p.read("/proc/uptime"); err != nil {
		status, reason := statusForErr(err)
		fail("linux:system:0/uptime.seconds", status, reason)
	} else if up, ok := parseUptime(data); ok {
		set("linux:system:0/uptime.seconds", up)
	} else {
		fail("linux:system:0/uptime.seconds", domain.StatusError, "malformed /proc/uptime")
	}

	for _, m := range p.mounts {
		devID := diskDeviceID(m)
		percentID, bytesID := devID+"/free.percent", devID+"/free.bytes"
		total, free, err := statfs(p.path(m.mount))
		if err != nil || total == 0 {
			reason := "filesystem not readable"
			if err != nil {
				_, reason = statusForErr(err)
			}
			fail(percentID, domain.StatusUnavailable, reason)
			fail(bytesID, domain.StatusUnavailable, reason)
			continue
		}
		set(percentID, float64(free)/float64(total)*100)
		set(bytesID, float64(free))
	}

	for _, nic := range p.nics {
		devID := "linux:net:" + sanitize(nic)
		rx, rxErr := p.readUint("/sys/class/net/" + nic + "/statistics/rx_bytes")
		tx, txErr := p.readUint("/sys/class/net/" + nic + "/statistics/tx_bytes")
		if rxErr != nil {
			status, reason := statusForErr(rxErr)
			fail(devID+"/rx.bytes_per_sec", status, reason)
		} else if rate, ok := p.counter(p.rx, nic).Rate(rx, now); ok {
			set(devID+"/rx.bytes_per_sec", rate)
		} else {
			fail(devID+"/rx.bytes_per_sec", domain.StatusUnavailable, "baseline pending")
		}
		if txErr != nil {
			status, reason := statusForErr(txErr)
			fail(devID+"/tx.bytes_per_sec", status, reason)
		} else if rate, ok := p.counter(p.tx, nic).Rate(tx, now); ok {
			set(devID+"/tx.bytes_per_sec", rate)
		} else {
			fail(devID+"/tx.bytes_per_sec", domain.StatusUnavailable, "baseline pending")
		}
	}

	// hwmon and thermal-zone inputs: one bounded file read per declared sensor.
	for sensorID, src := range p.files {
		raw, err := p.readTrimErr(src.path)
		if err != nil {
			status, reason := statusForErr(err)
			fail(sensorID, status, reason)
			continue
		}
		v, ok := parseNumber(raw)
		if !ok {
			fail(sensorID, domain.StatusError, "unparseable sysfs value")
			continue
		}
		set(sensorID, v*src.scale)
	}

	var batch domain.SampleBatch
	for _, sen := range p.sensors {
		if len(ids) > 0 && !contains(ids, sen.ID) {
			continue
		}
		r, ok := out[sen.ID]
		if !ok {
			r = reading{status: domain.StatusUnavailable, reason: "not reported"}
		}
		batch.Readings = append(batch.Readings, domain.Reading{
			SensorID: sen.ID, Value: r.value, Unit: sen.Unit, Status: r.status,
			Source: sen.Source, Timestamp: now, Sequence: p.seq, Reason: r.reason,
		})
	}
	return batch, nil
}

// cpuLoads turns /proc/stat counters into percentages. It mirrors domain
// CounterState semantics: first observation primes, resets drop the sample.
func (p *Provider) cpuLoads(agg cpuTimes, cores []cpuTimes) map[string]float64 {
	out := map[string]float64{}
	cur := append([]cpuTimes{agg}, cores...)
	if !p.cpuPrimed {
		p.cpuPrev = cur
		p.cpuPrimed = true
		return out
	}
	for i := 0; i < len(cur) && i < len(p.cpuPrev); i++ {
		v, ok := loadDelta(p.cpuPrev[i], cur[i])
		if !ok {
			continue
		}
		if i == 0 {
			out["linux:cpu:0/load.total"] = v
		} else {
			out[fmt.Sprintf("linux:cpu:0/load.core%d", i-1)] = v
		}
	}
	p.cpuPrev = cur
	return out
}

// clamp keeps a derived percentage inside 0..100.
func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func loadDelta(prev, cur cpuTimes) (float64, bool) {
	if cur.total <= prev.total || cur.idle < prev.idle {
		return 0, false
	}
	dtotal := cur.total - prev.total
	didle := cur.idle - prev.idle
	if didle > dtotal {
		return 0, false
	}
	return float64(dtotal-didle) / float64(dtotal) * 100, true
}

func (p *Provider) clockMHz(path string, core int) (float64, bool) {
	if path != "" {
		// cpufreq reports kHz.
		if khz, err := p.readUint(path); err == nil && khz > 0 {
			return float64(khz) / 1000, true
		}
	}
	if core < len(p.coreFallback) && p.coreFallback[core] > 0 {
		return p.coreFallback[core], true
	}
	return 0, false
}

func (p *Provider) discoverLocked() {
	p.discoverCPU()
	p.discoverMemory()
	p.discoverOS()
	p.discoverFirmware()
	p.discoverStorage()
	p.discoverNetwork()
	p.discoverThermal()

	p.addSensor(domain.Sensor{
		ID: "linux:system:0/uptime.seconds", DeviceID: "linux:system:0", MetricKey: "uptime",
		Name: "Uptime", Unit: "s", Source: "/proc/uptime",
	})

	// Out-of-scope collectors are declared so diagnostics show "not implemented"
	// instead of silently missing data.
	p.addCap("power.battery", domain.StatusUnsupported, "power_supply collector out of scope")
	p.addCap("gpu.sensors", domain.StatusUnsupported, "DRM GPU collector out of scope")

	sort.Slice(p.devices, func(i, j int) bool { return p.devices[i].ID < p.devices[j].ID })
	sort.Slice(p.sensors, func(i, j int) bool { return p.sensors[i].ID < p.sensors[j].ID })
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

var _ domain.Provider = (*Provider)(nil)
