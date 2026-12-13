//go:build windows

package lhm

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	ole "github.com/go-ole/go-ole"

	"kitsunehw/internal/domain"
)

const (
	id            = "lhm"
	source        = "LibreHardwareMonitor WMI"
	refreshPeriod = 2 * time.Second
	queryTimeout  = 3 * time.Second
)

// mappedTypes limits the mirror to readings the native collector does not
// produce. Load, clock and control channels stay out. Identifier paths are
// lowercase.
var mappedTypes = map[string]struct{ key, unit string }{
	"temperature": {"temp", "C"},
	"fan":         {"fan", "RPM"},
	"voltage":     {"voltage", "V"},
	"power":       {"power", "W"},
}

type Provider struct {
	once sync.Once

	mu        sync.Mutex
	devices   []domain.Device
	sensors   []domain.Sensor
	caps      []domain.Capability
	seq       uint64
	rows      []sensorRow
	names     map[string]string
	rowsAt    time.Time
	lastErr   error
	halted    bool
	readRows  func(time.Duration) ([]sensorRow, error)
	readNames func(time.Duration) (map[string]string, error)
	refreshed bool
}

func New() *Provider {
	return &Provider{readRows: readSensors, readNames: readHardwareNames}
}

func (p *Provider) ID() string   { return id }
func (p *Provider) Close() error { return nil }

func (p *Provider) ensureDiscovered() {
	p.once.Do(func() {
		rows, err := p.readRows(queryTimeout)
		names := map[string]string{}
		// Names are decorative: a failure here must not hide otherwise readable
		// readings, so it is ignored and the device falls back to its path.
		if err == nil {
			if n, nameErr := p.readNames(queryTimeout); nameErr == nil {
				names = n
			}
		}

		p.mu.Lock()
		defer p.mu.Unlock()
		p.refreshed = true
		if errors.Is(err, errTimeout) {
			p.halted = true
		}
		p.apply(rows, names, err, time.Now())
	})
}

func (p *Provider) Capabilities(ctx context.Context) ([]domain.Capability, error) {
	p.ensureDiscovered()
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]domain.Capability(nil), p.caps...), nil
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

// apply records one read and rebuilds the declared device/sensor set. The
// namespace is either readable (rows mapped) or absent (capabilities explain
// why); both are normal outcomes on a host without LibreHardwareMonitor.
func (p *Provider) apply(rows []sensorRow, names map[string]string, err error, at time.Time) {
	p.rows = rows
	p.names = names
	p.rowsAt = at
	p.lastErr = err

	p.devices = nil
	p.sensors = nil
	p.caps = nil

	if err != nil {
		status, reason := describeError(err)
		p.caps = append(p.caps,
			domain.Capability{ID: "lhm.wmi", Status: status, Reason: reason},
			domain.Capability{ID: "lhm.sensors", Status: status, Reason: reason},
		)
		return
	}

	p.caps = append(p.caps, domain.Capability{ID: "lhm.wmi", Status: domain.StatusOK})

	devices := map[string]*domain.Device{}
	seen := map[string]bool{}
	for _, row := range rows {
		deviceID, sensorID, metricKey, unit, hwPath, channel, ok := parseRow(row)
		if !ok || seen[sensorID] {
			continue
		}
		seen[sensorID] = true
		if _, exists := devices[deviceID]; !exists {
			name := strings.TrimSpace(names[hwPath])
			if name == "" {
				name = hwPath
			}
			devices[deviceID] = &domain.Device{
				ID:          deviceID,
				Category:    deviceCategory(hwPath),
				DisplayName: name,
				Properties:  map[string]string{"identifier": hwPath, "provider": "LibreHardwareMonitor"},
			}
		}
		name := strings.TrimSpace(row.Name)
		if name == "" {
			name = metricKey + " " + channel
		}
		p.sensors = append(p.sensors, domain.Sensor{
			ID:        sensorID,
			DeviceID:  deviceID,
			MetricKey: metricKey,
			Channel:   channel,
			Name:      name,
			Unit:      unit,
			Source:    source,
		})
	}

	for _, dev := range devices {
		p.devices = append(p.devices, *dev)
	}
	sort.Slice(p.devices, func(i, j int) bool { return p.devices[i].ID < p.devices[j].ID })
	sort.Slice(p.sensors, func(i, j int) bool { return p.sensors[i].ID < p.sensors[j].ID })

	if len(p.sensors) == 0 {
		p.caps = append(p.caps, domain.Capability{
			ID:     "lhm.sensors",
			Status: domain.StatusUnsupported,
			Reason: "namespace reachable but no temperature/fan/voltage/power sensors reported",
		})
		return
	}
	p.caps = append(p.caps, domain.Capability{
		ID:     "lhm.sensors",
		Status: domain.StatusOK,
		Reason: fmt.Sprintf("%d sensors mirrored", len(p.sensors)),
	})
}

func (p *Provider) Sample(ctx context.Context, ids []string) (domain.SampleBatch, error) {
	p.ensureDiscovered()
	rows, err := p.snapshot()

	p.mu.Lock()
	defer p.mu.Unlock()

	now := time.Now().UTC()
	p.seq++

	values := make(map[string]float64, len(rows))
	if err == nil {
		for _, row := range rows {
			if _, sensorID, metricKey, _, _, _, ok := parseRow(row); ok {
				// LibreHardwareMonitor publishes Value = sensor.Value ?? 0, so a
				// zero temperature is missing data, not 0 C. Zero fan/voltage/power
				// can be real (idle fan, off rail), so only temperature is filtered.
				if metricKey == "temp" && row.Value == 0 {
					continue
				}
				values[sensorID] = row.Value
			}
		}
	}

	var batch domain.SampleBatch
	status, reason := domain.StatusOK, ""
	if err != nil {
		status, reason = describeError(err)
		// A missing namespace is expected when the user does not run
		// LibreHardwareMonitor; only real faults should turn the provider red.
		if status == domain.StatusError {
			batch.Errors = append(batch.Errors, "lhm: "+reason)
		}
	}
	for _, sen := range p.sensors {
		if len(ids) > 0 && !contains(ids, sen.ID) {
			continue
		}
		reading := domain.Reading{
			SensorID: sen.ID, Unit: sen.Unit, Source: sen.Source,
			Timestamp: now, Sequence: p.seq,
		}
		if err != nil {
			reading.Status, reading.Reason = status, reason
		} else if v, ok := values[sen.ID]; ok {
			val := v
			reading.Value = &val
			reading.Status = domain.StatusOK
		} else {
			reading.Status = domain.StatusUnavailable
			reading.Reason = "sensor not reported by LibreHardwareMonitor"
		}
		batch.Readings = append(batch.Readings, reading)
	}
	return batch, nil
}

// snapshot returns the cached read while it is fresh, otherwise one new WMI
// query. After a timeout the provider stops polling: the abandoned COM goroutine
// cannot be cancelled, and further queries would leak more of them.
func (p *Provider) snapshot() ([]sensorRow, error) {
	p.mu.Lock()
	if p.halted || (p.refreshed && time.Since(p.rowsAt) < refreshPeriod) {
		rows, err := p.rows, p.lastErr
		p.mu.Unlock()
		return rows, err
	}
	p.mu.Unlock()

	rows, err := p.readRows(queryTimeout)
	now := time.Now()

	p.mu.Lock()
	defer p.mu.Unlock()
	p.refreshed = true
	if errors.Is(err, errTimeout) {
		p.halted = true
	}
	p.rows = rows
	p.rowsAt = now
	p.lastErr = err
	return rows, err
}

// describeError classifies the failure: a missing namespace means the external
// program is not providing data, while a timeout or access error is a fault.
func describeError(err error) (domain.Status, string) {
	if errors.Is(err, errTimeout) {
		return domain.StatusError, "LibreHardwareMonitor WMI query timed out"
	}
	var oleErr *ole.OleError
	if errors.As(err, &oleErr) {
		switch oleErr.Code() {
		case 0x8004100E, 0x80041010, 0x80041003, 0x800706BA, 0x8007045B, 0x80040154:
			return domain.StatusUnavailable, "LibreHardwareMonitor WMI namespace not available; run LibreHardwareMonitor 0.9.4 or older with WMI enabled (0.9.5+ removed WMI output)"
		}
	}
	return domain.StatusError, err.Error()
}

// parseRow splits an identifier such as /amdcpu/0/temperature/2 into the
// hardware path (/amdcpu/0), the sensor type and its per-hardware index. The
// hardware path is also the sensor's Parent identifier.
func parseRow(row sensorRow) (deviceID, sensorID, metricKey, unit, hwPath, channel string, ok bool) {
	parts := strings.Split(strings.Trim(row.Identifier, "/"), "/")
	if len(parts) < 4 {
		return "", "", "", "", "", "", false
	}
	st, exists := mappedTypes[strings.ToLower(parts[len(parts)-2])]
	channel = parts[len(parts)-1]
	if !exists || channel == "" {
		return "", "", "", "", "", "", false
	}
	hwPath = "/" + strings.Join(parts[:len(parts)-2], "/")
	deviceID = "lhm:" + strings.Join(parts[:len(parts)-2], ":")
	sensorID = deviceID + "/" + st.key + "." + channel
	return deviceID, sensorID, st.key, st.unit, hwPath, channel, true
}

func deviceCategory(hwPath string) string {
	switch {
	case strings.Contains(hwPath, "cpu"):
		return "cpu"
	case strings.Contains(hwPath, "gpu"):
		return "gpu"
	case strings.Contains(hwPath, "lpc"), strings.Contains(hwPath, "superio"),
		strings.Contains(hwPath, "motherboard"), strings.Contains(hwPath, "mainboard"):
		return "motherboard"
	case strings.Contains(hwPath, "hdd"), strings.Contains(hwPath, "nvme"), strings.Contains(hwPath, "ssd"), strings.Contains(hwPath, "storage"):
		return "storage"
	case strings.Contains(hwPath, "battery"):
		return "power"
	case strings.Contains(hwPath, "net"):
		return "network"
	}
	return "other"
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}
