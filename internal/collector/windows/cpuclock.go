//go:build windows

package windows

import (
	"fmt"
	"runtime"
	"unsafe"

	"kitsunehw/internal/domain"
)

// CPU clock from CallNtPowerInformation(ProcessorInformation): documented,
// unprivileged. Returns current/max MHz per logical processor. Returns
// STATUS_BUFFER_TOO_SMALL style codes if the array is short, so size it by CPU count.

const processorInformation = 11

// processorPowerInformation mirrors PROCESSOR_POWER_INFORMATION (24 bytes).
type processorPowerInformation struct {
	Number           uint32
	MaxMhz           uint32
	CurrentMhz       uint32
	MhzLimit         uint32
	MaxIdleState     uint32
	CurrentIdleState uint32
}

var procCallNtPowerInformation = powrprof.NewProc("CallNtPowerInformation")

func queryCPUClock() ([]processorPowerInformation, error) {
	n := runtime.NumCPU()
	if n == 0 {
		n = 1
	}
	buf := make([]processorPowerInformation, n)
	var returned uint32
	status, _, _ := procCallNtPowerInformation.Call(
		processorInformation,
		0, 0,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))*unsafe.Sizeof(buf[0]),
		uintptr(unsafe.Pointer(&returned)),
	)
	if status != 0 {
		return nil, fmt.Errorf("CallNtPowerInformation(ProcessorInformation) status 0x%x", status)
	}
	count := int(returned) / int(unsafe.Sizeof(buf[0]))
	if count <= 0 || count > len(buf) {
		count = len(buf)
	}
	return buf[:count], nil
}

func (p *Provider) discoverCPUClock() {
	infos, err := queryCPUClock()
	if err != nil {
		p.caps = append(p.caps, domain.Capability{ID: "cpu.clock", Status: domain.StatusError, Reason: err.Error()})
		return
	}
	if p.cpuMaxMhz == 0 {
		for _, info := range infos {
			if info.MaxMhz > p.cpuMaxMhz {
				p.cpuMaxMhz = info.MaxMhz
			}
		}
	}
	p.addSensor(domain.Sensor{ID: "win:cpu:0/clock.max", DeviceID: "win:cpu:0", MetricKey: "clock", Channel: "max", Name: "CPU Max Clock", Unit: "MHz", Source: "CallNtPowerInformation"})
	for i := range infos {
		p.addSensor(domain.Sensor{
			ID:        fmt.Sprintf("win:cpu:0/clock.core%d", i),
			DeviceID:  "win:cpu:0",
			MetricKey: "clock",
			Channel:   fmt.Sprintf("core%d", i),
			Name:      fmt.Sprintf("CPU Core %d Clock", i),
			Unit:      "MHz",
			Source:    "CallNtPowerInformation",
		})
	}
	p.caps = append(p.caps, domain.Capability{ID: "cpu.clock", Status: domain.StatusOK})
}

// sampleCPUClock returns current MHz per core plus the max clock, keyed by sensor
// ID. It runs on every Sample call; each reading is instantaneous, no baseline.
func (p *Provider) sampleCPUClock(emit func(string, string, string, *float64, domain.Status, string)) {
	infos, err := queryCPUClock()
	if err != nil {
		p.emitCPUClockAll(emit, nil, domain.StatusError, err.Error())
		return
	}
	readings := map[string]float64{}
	for i, info := range infos {
		readings[fmt.Sprintf("win:cpu:0/clock.core%d", i)] = float64(info.CurrentMhz)
		if info.MaxMhz > p.cpuMaxMhz {
			p.cpuMaxMhz = info.MaxMhz
		}
	}
	if p.cpuMaxMhz > 0 {
		readings["win:cpu:0/clock.max"] = float64(p.cpuMaxMhz)
	}
	p.emitCPUClockAll(emit, readings, domain.StatusOK, "")
}

func (p *Provider) emitCPUClockAll(emit func(string, string, string, *float64, domain.Status, string), readings map[string]float64, status domain.Status, reason string) {
	for _, sen := range p.sensors {
		if sen.DeviceID != "win:cpu:0" || sen.MetricKey != "clock" {
			continue
		}
		if v, ok := readings[sen.ID]; ok {
			val := v
			emit(sen.ID, "MHz", sen.Source, &val, domain.StatusOK, "")
		} else if status == domain.StatusOK {
			emit(sen.ID, "MHz", sen.Source, nil, domain.StatusUnavailable, "core not reported")
		} else {
			emit(sen.ID, "MHz", sen.Source, nil, status, reason)
		}
	}
}
