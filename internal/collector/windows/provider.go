//go:build windows

// Package windows collects Windows inventory and live metrics with documented
// Win32 APIs only: no WMI, no PowerShell, no drivers, no elevation.
package windows

import (
	"context"
	"fmt"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows/registry"

	"kitsunehw/internal/domain"
)

const id = "windows"

type Provider struct {
	mu          sync.Mutex
	discovered  bool
	devices     []domain.Device
	sensors     []domain.Sensor
	caps        []domain.Capability
	seq         uint64
	cpuPrev     []cpuTimes
	netRx       map[uint32]*domain.Counter32
	netTx       map[uint32]*domain.Counter32
	drives      []string
	nicKeys     map[uint32]string
	storages    []storageDevice
	cpuMaxMhz   uint32
	gpuQuery    *gpuQuery
	gpuAdapters []gpuPDHAdapter
}

func New() *Provider {
	return &Provider{netRx: map[uint32]*domain.Counter32{}, netTx: map[uint32]*domain.Counter32{}}
}

func (p *Provider) ID() string { return id }
func (p *Provider) Close() error {
	p.gpuQuery.Close()
	return nil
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
	p.devices = nil
	p.sensors = nil
	p.caps = nil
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
	if len(d.Properties) > 0 {
		p.caps = append(p.caps, domain.Capability{ID: "inventory." + d.Category, Status: domain.StatusOK})
	}
}

func (p *Provider) addSensor(s domain.Sensor) {
	p.sensors = append(p.sensors, s)
}

func (p *Provider) discoverLocked() {
	p.discoverCPU()
	p.discoverCPUClock()
	p.discoverMemory()
	p.discoverMemoryModules()
	p.discoverOS()
	p.discoverFirmware()
	p.discoverDisks()
	p.discoverNICs()
	p.addSensor(domain.Sensor{
		ID: "win:system:0/uptime.seconds", DeviceID: "win:system:0", MetricKey: "uptime", Name: "Uptime",
		Unit: "s", Source: "GetTickCount64",
	})
	p.discoverStorage()
	p.discoverGPU()
	p.discoverPower()
}

func (p *Provider) discoverFirmware() {
	bios := map[string]string{
		"baseboardManufacturer": "BaseBoardManufacturer",
		"baseboardProduct":      "BaseBoardProduct",
		"baseboardVersion":      "BaseBoardVersion",
		"biosVendor":            "BIOSVendor",
		"biosVersion":           "BIOSVersion",
		"biosReleaseDate":       "BIOSReleaseDate",
		"systemManufacturer":    "SystemManufacturer",
		"systemProductName":     "SystemProductName",
		"systemFamily":          "SystemFamily",
	}
	props := map[string]string{}
	for key, regName := range bios {
		if v := readString(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\BIOS`, regName); v != "" {
			props[key] = v
		}
	}
	if len(props) == 0 {
		p.caps = append(p.caps, domain.Capability{ID: "inventory.firmware", Status: domain.StatusUnavailable, Reason: "BIOS registry keys missing"})
		return
	}
	name := props["baseboardManufacturer"] + " " + props["baseboardProduct"]
	if strings.TrimSpace(name) == "" {
		name = "Motherboard"
	}
	p.addDevice(domain.Device{ID: "win:board:0", Category: "motherboard", DisplayName: strings.TrimSpace(name), Properties: props})
}

func (p *Provider) discoverOS() {
	props := map[string]string{
		"architecture": runtime.GOARCH,
	}
	if major, minor, build, ok := osVersion(); ok {
		props["version"] = fmt.Sprintf("%d.%d", major, minor)
		props["build"] = fmt.Sprintf("%d", build)
	}
	if v := readString(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, "ProductName"); v != "" {
		props["productName"] = v
	}
	if v := readString(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, "DisplayVersion"); v != "" {
		props["displayVersion"] = v
	}
	if v := readString(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, "CurrentBuild"); v != "" {
		props["currentBuild"] = v
	}
	if v := readString(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, "UBR"); v != "" {
		props["ubr"] = v
	}
	name := props["productName"]
	if name == "" {
		name = "Windows"
	}
	p.addDevice(domain.Device{ID: "win:os:0", Category: "os", DisplayName: name, Properties: props})
}

func (p *Provider) discoverCPU() {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE)
	if err != nil {
		p.caps = append(p.caps, domain.Capability{ID: "inventory.cpu", Status: domain.StatusError, Reason: err.Error()})
		return
	}
	defer key.Close()
	props := map[string]string{}
	if v, _, err := key.GetStringValue("ProcessorNameString"); err == nil {
		props["model"] = strings.TrimSpace(v)
	}
	if v, _, err := key.GetStringValue("VendorIdentifier"); err == nil {
		props["vendor"] = strings.TrimSpace(v)
	}
	if v, _, err := key.GetStringValue("Identifier"); err == nil {
		props["identifier"] = strings.TrimSpace(v)
	}
	if v, _, err := key.GetIntegerValue("~MHz"); err == nil {
		props["ratedClockMHz"] = fmt.Sprintf("%d", v)
	}
	props["logicalProcessors"] = fmt.Sprintf("%d", runtime.NumCPU())
	props["architecture"] = runtime.GOARCH
	name := props["model"]
	if name == "" {
		name = "CPU"
	}
	p.addDevice(domain.Device{ID: "win:cpu:0", Category: "cpu", DisplayName: name, Properties: props})
	p.addSensor(domain.Sensor{
		ID: "win:cpu:0/load.total", DeviceID: "win:cpu:0", MetricKey: "load", Channel: "total",
		Name: "CPU Total Load", Unit: "%", Source: "NtQuerySystemInformation",
	})
	for i := 0; i < runtime.NumCPU(); i++ {
		p.addSensor(domain.Sensor{
			ID:        fmt.Sprintf("win:cpu:0/load.core%d", i),
			DeviceID:  "win:cpu:0",
			MetricKey: "load",
			Channel:   fmt.Sprintf("core%d", i),
			Name:      fmt.Sprintf("CPU Core %d Load", i),
			Unit:      "%",
			Source:    "NtQuerySystemInformation",
		})
	}
}

func (p *Provider) discoverMemory() {
	props := map[string]string{}
	if mem, ok := memoryStatus(); ok {
		props["totalBytes"] = fmt.Sprintf("%d", mem.TotalPhys)
		props["availableBytes"] = fmt.Sprintf("%d", mem.AvailPhys)
		props["loadPercent"] = fmt.Sprintf("%d", mem.MemoryLoad)
	}
	p.addDevice(domain.Device{ID: "win:mem:0", Category: "memory", DisplayName: "Physical Memory", Properties: props})
	p.addSensor(domain.Sensor{ID: "win:mem:0/used.percent", DeviceID: "win:mem:0", MetricKey: "used", Channel: "percent", Name: "Memory Used", Unit: "%", Source: "GlobalMemoryStatusEx"})
	p.addSensor(domain.Sensor{ID: "win:mem:0/available.bytes", DeviceID: "win:mem:0", MetricKey: "available", Channel: "bytes", Name: "Memory Available", Unit: "B", Source: "GlobalMemoryStatusEx"})
}

func (p *Provider) discoverDisks() {
	drives, err := logicalDrives()
	if err != nil {
		p.caps = append(p.caps, domain.Capability{ID: "inventory.storage", Status: domain.StatusError, Reason: err.Error()})
		return
	}
	p.drives = drives
	for _, d := range drives {
		root := d
		if !strings.HasSuffix(root, `\`) {
			root += `\`
		}
		label, fs, ok := volumeInfo(root)
		if !ok {
			continue
		}
		devID := "win:disk:" + strings.TrimRight(strings.TrimSuffix(d, ":"), `\`)
		props := map[string]string{"root": root, "filesystem": fs}
		if label != "" {
			props["label"] = label
		}
		if _, total, free, err := diskFree(root); err == nil {
			props["totalBytes"] = fmt.Sprintf("%d", total)
			props["freeBytes"] = fmt.Sprintf("%d", free)
		}
		name := strings.TrimSpace(label + " (" + d + ")")
		if name == "" {
			name = d
		}
		p.addDevice(domain.Device{ID: devID, Category: "storage", DisplayName: name, Properties: props})
		p.addSensor(domain.Sensor{ID: devID + "/free.percent", DeviceID: devID, MetricKey: "free", Channel: "percent", Name: "Free Space " + d, Unit: "%", Source: "GetDiskFreeSpaceEx"})
		p.addSensor(domain.Sensor{ID: devID + "/free.bytes", DeviceID: devID, MetricKey: "free", Channel: "bytes", Name: "Free Bytes " + d, Unit: "B", Source: "GetDiskFreeSpaceEx"})
	}
}

func (p *Provider) discoverNICs() {
	rows, err := ifTable()
	if err != nil {
		p.caps = append(p.caps, domain.Capability{ID: "inventory.network", Status: domain.StatusError, Reason: err.Error()})
		return
	}
	p.nicKeys = map[uint32]string{}
	// Filter-binding pseudo-adapters share MAC and counters with their parent and
	// add a "-0000" suffix. Keep the shortest description per MAC.
	best := map[string]netRow{}
	for _, r := range rows {
		if r.Type == 24 || r.DescrLen == 0 {
			continue // loopback or unnamed
		}
		if r.MAC == "" {
			continue
		}
		if prev, ok := best[r.MAC]; !ok || len(r.Description) < len(prev.Description) {
			best[r.MAC] = r
		}
	}
	chosen := make([]netRow, 0, len(best))
	for _, r := range best {
		chosen = append(chosen, r)
	}
	sort.Slice(chosen, func(i, j int) bool { return chosen[i].Index < chosen[j].Index })
	for _, r := range chosen {
		key := fmt.Sprintf("nic%d", r.Index)
		p.nicKeys[r.Index] = key
		devID := "win:net:" + key
		props := map[string]string{
			"description": r.Description,
			"mtu":         fmt.Sprintf("%d", r.MTU),
			"type":        fmt.Sprintf("%d", r.Type),
			"operStatus":  fmt.Sprintf("%d", r.OperStatus),
		}
		if r.MAC != "" {
			props["mac"] = r.MAC
		}
		p.addDevice(domain.Device{ID: devID, Category: "network", DisplayName: r.Description, Properties: props})
		p.addSensor(domain.Sensor{ID: devID + "/rx.bytes_per_sec", DeviceID: devID, MetricKey: "rx", Channel: "bytes_per_sec", Name: "RX " + r.Description, Unit: "B/s", Source: "GetIfTable"})
		p.addSensor(domain.Sensor{ID: devID + "/tx.bytes_per_sec", DeviceID: devID, MetricKey: "tx", Channel: "bytes_per_sec", Name: "TX " + r.Description, Unit: "B/s", Source: "GetIfTable"})
	}
	sort.Slice(p.sensors, func(i, j int) bool { return p.sensors[i].ID < p.sensors[j].ID })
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

	cpuReadings, err := p.sampleCPU()
	if err != nil {
		batch.Errors = append(batch.Errors, "cpu: "+err.Error())
	}
	// Emit every declared CPU sensor: missing from the map means no baseline yet,
	// which is unavailable, not zero.
	for _, sen := range p.sensors {
		if sen.DeviceID != "win:cpu:0" || sen.MetricKey != "load" {
			continue
		}
		if err != nil {
			emit(sen.ID, "%", sen.Source, nil, domain.StatusError, err.Error())
			continue
		}
		if v, ok := cpuReadings[sen.ID]; ok {
			val := v
			emit(sen.ID, "%", sen.Source, &val, domain.StatusOK, "")
		} else {
			emit(sen.ID, "%", sen.Source, nil, domain.StatusUnavailable, "baseline pending")
		}
	}
	p.sampleCPUClock(emit)

	if mem, ok := memoryStatus(); ok {
		used := float64(mem.MemoryLoad)
		avail := float64(mem.AvailPhys)
		emit("win:mem:0/used.percent", "%", "GlobalMemoryStatusEx", &used, domain.StatusOK, "")
		emit("win:mem:0/available.bytes", "B", "GlobalMemoryStatusEx", &avail, domain.StatusOK, "")
	} else {
		emit("win:mem:0/used.percent", "%", "GlobalMemoryStatusEx", nil, domain.StatusError, "GlobalMemoryStatusEx failed")
	}

	for _, d := range p.drives {
		devID := "win:disk:" + strings.TrimRight(strings.TrimSuffix(d, ":"), `\`)
		root := d
		if !strings.HasSuffix(root, `\`) {
			root += `\`
		}
		_, total, free, err := diskFree(root)
		if err != nil || total == 0 {
			reason := "drive unavailable"
			if err != nil {
				reason = err.Error()
			}
			emit(devID+"/free.percent", "%", "GetDiskFreeSpaceEx", nil, domain.StatusUnavailable, reason)
			emit(devID+"/free.bytes", "B", "GetDiskFreeSpaceEx", nil, domain.StatusUnavailable, reason)
			continue
		}
		pct := float64(free) / float64(total) * 100
		freeBytes := float64(free)
		emit(devID+"/free.percent", "%", "GetDiskFreeSpaceEx", &pct, domain.StatusOK, "")
		emit(devID+"/free.bytes", "B", "GetDiskFreeSpaceEx", &freeBytes, domain.StatusOK, "")
	}

	rows, err := ifTable()
	if err != nil {
		batch.Errors = append(batch.Errors, "network: "+err.Error())
	} else {
		for _, r := range rows {
			key, ok := p.nicKeys[r.Index]
			if !ok {
				continue
			}
			devID := "win:net:" + key
			rx, okRx := p.counter32(p.netRx, r.Index).Rate(r.InOctets, now)
			tx, okTx := p.counter32(p.netTx, r.Index).Rate(r.OutOctets, now)
			emitStatus := func(sensorID string, v float64, ok bool) {
				if ok {
					val := v
					emit(sensorID, "B/s", "GetIfTable", &val, domain.StatusOK, "")
				} else {
					emit(sensorID, "B/s", "GetIfTable", nil, domain.StatusUnavailable, "baseline pending")
				}
			}
			emitStatus(devID+"/rx.bytes_per_sec", rx, okRx)
			emitStatus(devID+"/tx.bytes_per_sec", tx, okTx)
		}
	}

	if up, ok := uptimeSeconds(); ok {
		v := float64(up)
		emit("win:system:0/uptime.seconds", "s", "GetTickCount64", &v, domain.StatusOK, "")
	}
	p.sampleStorage(emit)
	p.samplePower(emit)
	p.sampleGPU(emit)
	return batch, nil
}

func (p *Provider) counter32(m map[uint32]*domain.Counter32, index uint32) *domain.Counter32 {
	c, ok := m[index]
	if !ok {
		c = &domain.Counter32{}
		m[index] = c
	}
	return c
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

func readString(root registry.Key, path, name string) string {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, err := k.GetStringValue(name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(v)
}
