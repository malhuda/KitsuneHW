//go:build windows

package windows

import (
	"fmt"
	"unsafe"

	"kitsunehw/internal/domain"
)

// Battery and AC state come from GetSystemPowerStatus: documented, unprivileged,
// no WMI and no power-scheme change. Design capacity, wear and cycle count are
// not exposed by that API, so they stay absent rather than guessed.
const (
	batteryFlagNoBattery  = 128
	batteryFlagCharging   = 8
	batteryPercentUnknown = 255
	batteryLifeUnknown    = 0xFFFFFFFF
)

type powerStatus struct {
	ACLineStatus byte
	BatteryFlag  byte
	BatteryLife  byte // BatteryLifePercent
	SystemStatus byte
	BatteryLeft  uint32
	BatteryFull  uint32
}

func systemPowerStatus() (powerStatus, bool) {
	var s powerStatus
	r, _, _ := procGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&s)))
	return s, r != 0
}

func (s powerStatus) present() bool {
	return s.BatteryFlag&batteryFlagNoBattery == 0 && s.BatteryFlag != 255
}
func (s powerStatus) online() bool   { return s.ACLineStatus == 1 }
func (s powerStatus) charging() bool { return s.BatteryFlag&batteryFlagCharging != 0 }

func (p *Provider) discoverPower() {
	status, ok := systemPowerStatus()
	if !ok {
		p.caps = append(p.caps, domain.Capability{ID: "inventory.power", Status: domain.StatusError, Reason: "GetSystemPowerStatus failed"})
		return
	}
	props := map[string]string{"acOnline": fmt.Sprintf("%t", status.online())}
	if status.present() {
		props["batteryPresent"] = "true"
		if status.BatteryLife != batteryPercentUnknown {
			props["chargePercent"] = fmt.Sprintf("%d", status.BatteryLife)
		}
		if status.charging() {
			props["charging"] = "true"
		}
	} else {
		props["batteryPresent"] = "false"
	}
	display := "AC Power"
	if status.present() {
		display = "Battery"
	}
	p.addDevice(domain.Device{ID: "win:power:0", Category: "power", DisplayName: display, Properties: props})
	if status.present() {
		p.addSensor(domain.Sensor{ID: "win:power:0/charge.percent", DeviceID: "win:power:0", MetricKey: "charge", Channel: "percent", Name: "Battery Charge", Unit: "%", Source: "GetSystemPowerStatus"})
		p.addSensor(domain.Sensor{ID: "win:power:0/ac.online", DeviceID: "win:power:0", MetricKey: "ac", Channel: "online", Name: "AC Online", Unit: "state", Source: "GetSystemPowerStatus"})
		if status.BatteryLeft != batteryLifeUnknown {
			p.addSensor(domain.Sensor{ID: "win:power:0/runtime.seconds", DeviceID: "win:power:0", MetricKey: "runtime", Channel: "seconds", Name: "Battery Runtime Remaining", Unit: "s", Source: "GetSystemPowerStatus"})
		}
		if status.BatteryFull != 0 && status.BatteryFull != batteryLifeUnknown {
			p.addSensor(domain.Sensor{ID: "win:power:0/full.seconds", DeviceID: "win:power:0", MetricKey: "full", Channel: "seconds", Name: "Battery Runtime At Full", Unit: "s", Source: "GetSystemPowerStatus"})
		}
		p.caps = append(p.caps, domain.Capability{ID: "power.battery", Status: domain.StatusOK})
	} else {
		p.caps = append(p.caps, domain.Capability{ID: "power.battery", Status: domain.StatusUnavailable, Reason: "no system battery (desktop or battery removed)"})
	}
	p.caps = append(p.caps, domain.Capability{ID: "power.battery.wear", Status: domain.StatusUnsupported, Reason: "design capacity / cycle count need firmware or vendor APIs; GetSystemPowerStatus does not expose them"})
}

func (p *Provider) samplePower(emit func(string, string, string, *float64, domain.Status, string)) {
	status, ok := systemPowerStatus()
	if !ok {
		emit("win:power:0/charge.percent", "%", "GetSystemPowerStatus", nil, domain.StatusError, "GetSystemPowerStatus failed")
		return
	}
	if status.BatteryLife == batteryPercentUnknown {
		emit("win:power:0/charge.percent", "%", "GetSystemPowerStatus", nil, domain.StatusUnavailable, "BatteryLifePercent unknown")
	} else {
		v := float64(status.BatteryLife)
		emit("win:power:0/charge.percent", "%", "GetSystemPowerStatus", &v, domain.StatusOK, "")
	}
	ac := 0.0
	if status.online() {
		ac = 1
	}
	emit("win:power:0/ac.online", "state", "GetSystemPowerStatus", &ac, domain.StatusOK, "")

	if !status.present() {
		return // no battery: runtime sensors are not declared on this host
	}
	if status.BatteryLeft == batteryLifeUnknown {
		emit("win:power:0/runtime.seconds", "s", "GetSystemPowerStatus", nil, domain.StatusUnavailable, "BatteryLifeTime unknown")
	} else {
		v := float64(status.BatteryLeft)
		emit("win:power:0/runtime.seconds", "s", "GetSystemPowerStatus", &v, domain.StatusOK, "")
	}
	if status.BatteryFull == 0 || status.BatteryFull == batteryLifeUnknown {
		emit("win:power:0/full.seconds", "s", "GetSystemPowerStatus", nil, domain.StatusUnavailable, "BatteryFullLifeTime unknown")
	} else {
		v := float64(status.BatteryFull)
		emit("win:power:0/full.seconds", "s", "GetSystemPowerStatus", &v, domain.StatusOK, "")
	}
}

// batteryTimeRemaining is unused by sensors but kept out of the sample path;
// GetSystemPowerStatus reports seconds only on battery and "unlimited" on AC.
func batteryTimeRemaining(status powerStatus) (uint32, bool) {
	if status.online() || status.BatteryLeft == batteryLifeUnknown {
		return 0, false
	}
	return status.BatteryLeft, true
}

var procGetSystemPowerStatus = kernel32.NewProc("GetSystemPowerStatus")
