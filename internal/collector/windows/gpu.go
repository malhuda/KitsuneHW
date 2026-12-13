//go:build windows

package windows

import (
	"fmt"
	"sort"
	"strings"
	"syscall"

	"golang.org/x/sys/windows/registry"

	"kitsunehw/internal/domain"
)

// GPU inventory comes from the display adapter driver class registry key:
// documented, unprivileged, read-only, no COM/WMI. Utilisation and dedicated
// VRAM come from PDH (gpu_pdh.go). Temperature, clocks, fan and power have no
// documented unprivileged API and stay unsupported.
const displayClassGUID = `SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}`

type gpuAdapter struct {
	key    string
	props  map[string]string
	name   string
	driver string
}

func (p *Provider) discoverGPU() {
	root, err := registry.OpenKey(registry.LOCAL_MACHINE, displayClassGUID, registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE)
	if err != nil {
		status := domain.StatusUnavailable
		if err == syscall.ERROR_FILE_NOT_FOUND {
			status = domain.StatusUnsupported
		}
		p.caps = append(p.caps, domain.Capability{ID: "inventory.gpu", Status: status, Reason: err.Error()})
		return
	}
	defer root.Close()

	subkeys, err := root.ReadSubKeyNames(0)
	if err != nil {
		p.caps = append(p.caps, domain.Capability{ID: "inventory.gpu", Status: domain.StatusError, Reason: err.Error()})
		return
	}
	sort.Strings(subkeys)

	var adapters []gpuAdapter
	for _, sub := range subkeys {
		if len(sub) != 4 || strings.Trim(sub, "0123456789") != "" {
			continue // only the 0000..NNNN adapter instance keys
		}
		k, err := registry.OpenKey(root, sub, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		name := readKeyString(k, "DriverDesc")
		provider := readKeyString(k, "ProviderName")
		driver := readKeyString(k, "DriverVersion")
		if name == "" || strings.EqualFold(provider, "Microsoft") && driver == "" {
			// Software/remote display adapters without a driver are noise.
			k.Close()
			continue
		}
		props := map[string]string{"registryKey": sub}
		if provider != "" {
			props["vendor"] = provider
		}
		if driver != "" {
			props["driverVersion"] = driver
		}
		if v := readKeyString(k, "DriverDate"); v != "" {
			props["driverDate"] = v
		}
		if v := readKeyString(k, "HardwareInformation.ChipType"); v != "" {
			props["chipType"] = v
		}
		if v := readKeyString(k, "HardwareInformation.AdapterString"); v != "" {
			props["adapterString"] = v
		}
		if v := readKeyString(k, "HardwareInformation.BiosString"); v != "" {
			props["biosString"] = v
		}
		if v := readKeyString(k, "MatchingDeviceId"); v != "" {
			props["pnpId"] = v
		}
		if v, ok := readKeyUint32(k, "HardwareInformation.qwMemorySize"); ok {
			props["vramBytes"] = fmt.Sprintf("%d", v)
		} else if v, ok := readKeyUint32(k, "HardwareInformation.MemorySize"); ok {
			props["vramBytes"] = fmt.Sprintf("%d", v)
		}
		k.Close()
		adapters = append(adapters, gpuAdapter{key: sub, props: props, name: name, driver: driver})
	}

	if len(adapters) == 0 {
		p.caps = append(p.caps, domain.Capability{ID: "inventory.gpu", Status: domain.StatusUnavailable, Reason: "no display adapter driver class instances found"})
	} else {
		p.caps = append(p.caps, domain.Capability{ID: "inventory.gpu", Status: domain.StatusOK})
	}
	for i, a := range adapters {
		p.addDevice(domain.Device{
			ID:          fmt.Sprintf("win:gpu:%d", i),
			Category:    "gpu",
			DisplayName: a.name,
			Properties:  a.props,
		})
	}
	p.discoverGPUMetrics(adapters)
	p.caps = append(p.caps, domain.Capability{
		ID:     "gpu.sensors.temperature",
		Status: domain.StatusUnsupported,
		Reason: "PDH exposes no GPU temperature, clock, fan or power counter; those need a vendor SDK or driver",
	})
}

func readKeyString(k registry.Key, name string) string {
	v, _, err := k.GetStringValue(name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(v)
}

// readKeyUint32 accepts DWORD and little-endian REG_BINARY memory sizes, which
// display drivers use interchangeably for HardwareInformation.MemorySize.
func readKeyUint32(k registry.Key, name string) (uint64, bool) {
	if v, _, err := k.GetIntegerValue(name); err == nil {
		return v, true
	}
	buf, typ, err := k.GetBinaryValue(name)
	if err != nil || len(buf) == 0 || len(buf) > 8 {
		return 0, typ == registry.BINARY
	}
	var out uint64
	for i := len(buf) - 1; i >= 0; i-- {
		out = out<<8 | uint64(buf[i])
	}
	return out, true
}
