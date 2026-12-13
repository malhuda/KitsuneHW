//go:build linux

package linux

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"kitsunehw/internal/domain"
)

// maxCPUs and maxSensors bound discovery work on extreme hosts and containers.
const (
	maxCPUs    = 256
	maxSensors = 512
)

func (p *Provider) discoverCPU() {
	cpuInfo, _ := p.read("/proc/cpuinfo")
	model, vendor, mhz := readCPUInfo(cpuInfo)
	props := map[string]string{}
	if model != "" {
		props["model"] = model
	}
	if vendor != "" {
		props["vendor"] = vendor
	}
	if mhz > 0 {
		props["ratedClockMHz"] = fmt.Sprintf("%.0f", mhz)
	}
	freqCores := p.discoverCPUFreq()
	logical := p.cpuStatCores()
	if logical == 0 {
		logical = freqCores
	}
	if logical == 0 {
		logical = p.countCPUCores()
	}
	props["logicalProcessors"] = strconv.Itoa(logical)
	name := model
	if name == "" {
		name = "CPU"
	}
	p.addDevice(domain.Device{ID: "linux:cpu:0", Category: "cpu", DisplayName: name, Properties: props})

	p.addSensor(domain.Sensor{
		ID: "linux:cpu:0/load.total", DeviceID: "linux:cpu:0", MetricKey: "load", Channel: "total",
		Name: "CPU Total Load", Unit: "%", Source: "/proc/stat",
	})
	loadStatus, loadReason := domain.StatusOK, ""
	if logical == 0 {
		loadStatus, loadReason = domain.StatusUnavailable, "no /proc/stat cpu lines"
	} else {
		for i := 0; i < logical; i++ {
			p.addSensor(domain.Sensor{
				ID:       fmt.Sprintf("linux:cpu:0/load.core%d", i),
				DeviceID: "linux:cpu:0", MetricKey: "load", Channel: fmt.Sprintf("core%d", i),
				Name: fmt.Sprintf("CPU Core %d Load", i), Unit: "%", Source: "/proc/stat",
			})
		}
	}
	p.addCap("cpu.load", loadStatus, loadReason)
}

// discoverCPUFreq declares per-core clock sensors when cpufreq is exposed. It
// returns the number of detected cores so load sensors mirror the topology.
func (p *Provider) discoverCPUFreq() int {
	entries, err := os.ReadDir(p.path("/sys/devices/system/cpu"))
	if err != nil {
		p.addCap("cpu.clock", domain.StatusUnavailable, "/sys/devices/system/cpu not readable")
		return 0
	}
	cpuDirs := 0
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "cpu") {
			continue
		}
		if _, err := strconv.Atoi(strings.TrimPrefix(e.Name(), "cpu")); err != nil {
			continue
		}
		cpuDirs++
	}
	if cpuDirs > maxCPUs {
		cpuDirs = maxCPUs
	}

	maxKHz := uint64(0)
	for i := 0; i < cpuDirs; i++ {
		base := fmt.Sprintf("/sys/devices/system/cpu/cpu%d/cpufreq", i)
		path := ""
		if cur, err := p.readUint(base + "/scaling_cur_freq"); err == nil && cur > 0 {
			path = base + "/scaling_cur_freq"
		} else if cur, err := p.readUint(base + "/cpuinfo_cur_freq"); err == nil && cur > 0 {
			path = base + "/cpuinfo_cur_freq"
		}
		p.coreFreqPaths = append(p.coreFreqPaths, path)
		if v, err := p.readUint(base + "/cpuinfo_max_freq"); err == nil && v > maxKHz {
			maxKHz = v
		}
		if v, err := p.readUint(base + "/scaling_max_freq"); err == nil && v > maxKHz {
			maxKHz = v
		}
	}
	if cpuDirs == 0 {
		p.addCap("cpu.clock", domain.StatusUnavailable, "cpufreq not exposed; CPU frequency unavailable")
		return 0
	}

	exposed := false
	for _, path := range p.coreFreqPaths {
		if path != "" {
			exposed = true
			break
		}
	}
	source := "cpufreq"
	if !exposed {
		source = "/proc/cpuinfo"
		if cpuInfo, err := p.read("/proc/cpuinfo"); err == nil {
			p.coreFallback = cpuInfoMHz(cpuInfo)
		}
		switch {
		case len(p.coreFallback) > 0:
			p.addCap("cpu.clock", domain.StatusOK, "")
		default:
			p.addCap("cpu.clock", domain.StatusUnsupported, "cpufreq and /proc/cpuinfo cpu MHz both absent")
		}
	}
	for i := range p.coreFreqPaths {
		p.addSensor(domain.Sensor{
			ID: fmt.Sprintf("linux:cpu:0/clock.core%d", i), DeviceID: "linux:cpu:0",
			MetricKey: "clock", Channel: fmt.Sprintf("core%d", i),
			Name: fmt.Sprintf("CPU Core %d Clock", i), Unit: "MHz", Source: source,
		})
	}
	if maxKHz > 0 {
		p.maxMHz = float64(maxKHz) / 1000
		p.addSensor(domain.Sensor{
			ID: "linux:cpu:0/clock.max", DeviceID: "linux:cpu:0", MetricKey: "clock", Channel: "max",
			Name: "CPU Max Clock", Unit: "MHz", Source: "cpufreq",
		})
	}
	if exposed {
		p.addCap("cpu.clock", domain.StatusOK, "")
	}
	return cpuDirs
}

// cpuStatCores counts per-core lines in /proc/stat, the same source the load
// sensors read, so load sensor count always matches sampled data.
func (p *Provider) cpuStatCores() int {
	data, err := p.read("/proc/stat")
	if err != nil {
		return 0
	}
	_, cores, err := parseCPUStat(data)
	if err != nil {
		return 0
	}
	if len(cores) > maxCPUs {
		return maxCPUs
	}
	return len(cores)
}

func (p *Provider) countCPUCores() int {
	data, err := p.read("/proc/cpuinfo")
	if err != nil {
		return 0
	}
	n := 0
	for _, line := range strings.Split(data, "\n") {
		if strings.HasPrefix(line, "processor") {
			n++
		}
	}
	if n > maxCPUs {
		n = maxCPUs
	}
	return n
}

func readCPUInfo(data string) (model, vendor string, mhz float64) {
	for _, line := range strings.Split(data, "\n") {
		key, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key, val := strings.TrimSpace(key), strings.TrimSpace(rest)
		switch key {
		case "model name":
			if model == "" {
				model = val
			}
		case "vendor_id", "CPU implementer":
			if vendor == "" {
				vendor = val
			}
		case "cpu MHz":
			if mhz == 0 {
				if v, err := strconv.ParseFloat(val, 64); err == nil {
					mhz = v
				}
			}
		}
	}
	return model, vendor, mhz
}

func cpuInfoMHz(data string) []float64 {
	var out []float64
	for _, line := range strings.Split(data, "\n") {
		key, rest, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(key) != "cpu MHz" {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(rest), 64)
		if err != nil {
			continue
		}
		out = append(out, v)
		if len(out) >= maxCPUs {
			break
		}
	}
	return out
}

func (p *Provider) discoverMemory() {
	props := map[string]string{}
	status := domain.StatusOK
	reason := ""
	if data, err := p.read("/proc/meminfo"); err != nil {
		status, reason = statusForErr(err)
	} else if mem := parseMemInfo(data); mem["MemTotal"] > 0 {
		props["totalBytes"] = strconv.FormatUint(mem["MemTotal"]*1024, 10)
		avail := mem["MemAvailable"]
		if avail == 0 {
			avail = mem["MemFree"]
		}
		if avail > 0 {
			props["availableBytes"] = strconv.FormatUint(avail*1024, 10)
		}
	} else {
		status, reason = domain.StatusError, "MemTotal missing from /proc/meminfo"
	}
	p.addDevice(domain.Device{ID: "linux:mem:0", Category: "memory", DisplayName: "Physical Memory", Properties: props})
	p.addSensor(domain.Sensor{ID: "linux:mem:0/used.percent", DeviceID: "linux:mem:0", MetricKey: "used", Channel: "percent", Name: "Memory Used", Unit: "%", Source: "/proc/meminfo"})
	p.addSensor(domain.Sensor{ID: "linux:mem:0/available.bytes", DeviceID: "linux:mem:0", MetricKey: "available", Channel: "bytes", Name: "Memory Available", Unit: "B", Source: "/proc/meminfo"})
	p.addCap("memory", status, reason)
}

func (p *Provider) discoverOS() {
	props := map[string]string{}
	name := ""
	if data, err := p.read("/etc/os-release"); err == nil {
		kv := parseOSRelease(data)
		if kv["PRETTY_NAME"] != "" {
			name = kv["PRETTY_NAME"]
		} else if kv["NAME"] != "" {
			name = kv["NAME"]
		}
		if v := kv["ID"]; v != "" {
			props["id"] = v
		}
		if v := kv["VERSION_ID"]; v != "" {
			props["version"] = v
		}
	}
	if name == "" {
		name = "Linux"
	}
	if kernel := p.readTrim("/proc/sys/kernel/osrelease"); kernel != "" {
		props["kernel"] = kernel
	}
	p.addDevice(domain.Device{ID: "linux:os:0", Category: "os", DisplayName: name, Properties: props})
	p.addCap("inventory.os", domain.StatusOK, "")
}

func parseOSRelease(data string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(data, "\n") {
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		out[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
	}
	return out
}

func (p *Provider) discoverFirmware() {
	props := map[string]string{}
	// Board/BIOS files live in /sys/class/dmi/id. Serial numbers usually need
	// root; they are skipped so redaction has nothing to strip.
	for key, file := range map[string]string{
		"baseboardManufacturer": "board_vendor",
		"baseboardProduct":      "board_name",
		"baseboardVersion":      "board_version",
		"biosVendor":            "bios_vendor",
		"biosVersion":           "bios_version",
		"biosReleaseDate":       "bios_date",
		"systemManufacturer":    "sys_vendor",
		"systemProductName":     "product_name",
		"systemFamily":          "product_family",
	} {
		if v := p.readTrim("/sys/class/dmi/id/" + file); v != "" {
			props[key] = v
		}
	}
	if len(props) == 0 {
		p.addCap("inventory.firmware", domain.StatusUnavailable, "/sys/class/dmi/id not readable")
		return
	}
	name := strings.TrimSpace(props["baseboardManufacturer"] + " " + props["baseboardProduct"])
	if name == "" {
		name = "Motherboard"
	}
	p.addDevice(domain.Device{ID: "linux:board:0", Category: "motherboard", DisplayName: name, Properties: props})
	p.addCap("inventory.firmware", domain.StatusOK, "")
}

// mountPoint is one real filesystem from /proc/self/mounts.
type mountPoint struct {
	mount  string
	source string
	fstype string
}

// diskDeviceID keeps device identity in the mount source so a remount or bind
// mount does not renumber sensors. Non-device filesystems fall back to the
// mount path.
func diskDeviceID(m mountPoint) string {
	base := m.source
	if !strings.HasPrefix(base, "/dev/") || base == "" {
		base = m.mount
	}
	return "linux:disk:" + sanitize(strings.TrimPrefix(base, "/dev/"))
}

// realFS is the set of on-disk filesystems worth reporting. Pseudo filesystems
// (proc, sysfs, tmpfs, overlay, cgroup...) and bind projections are skipped so
// capacity rows stay meaningful instead of listing kernel mounts.
var realFS = map[string]bool{
	"ext2": true, "ext3": true, "ext4": true, "xfs": true, "btrfs": true, "zfs": true,
	"f2fs": true, "vfat": true, "msdos": true, "exfat": true, "ntfs": true, "ntfs3": true,
	"iso9660": true, "udf": true, "hfsplus": true, "jfs": true, "reiserfs": true,
}

func (p *Provider) discoverStorage() {
	data, err := p.read("/proc/self/mounts")
	if err != nil {
		status, reason := statusForErr(err)
		p.addCap("inventory.storage", status, reason)
		return
	}
	// Bind mounts and container projections repeat the same backing device, so
	// dedupe by mount source: one filesystem, one device.
	seen := map[string]bool{}
	for _, line := range strings.Split(data, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		source, mount, fstype := fields[0], unescapeMount(fields[1]), fields[2]
		if !realFS[fstype] || seen[source] {
			continue
		}
		seen[source] = true
		p.mounts = append(p.mounts, mountPoint{mount: mount, source: source, fstype: fstype})
	}
	if len(p.mounts) == 0 {
		p.addCap("inventory.storage", domain.StatusUnavailable, "no real filesystems in /proc/self/mounts")
		return
	}
	sort.Slice(p.mounts, func(i, j int) bool { return p.mounts[i].mount < p.mounts[j].mount })

	for _, m := range p.mounts {
		devID := diskDeviceID(m)
		props := map[string]string{"mount": m.mount, "filesystem": m.fstype, "device": m.source}
		if total, free, err := statfs(p.path(m.mount)); err == nil && total > 0 {
			props["totalBytes"] = strconv.FormatUint(total, 10)
			props["freeBytes"] = strconv.FormatUint(free, 10)
		}
		label := strings.TrimSpace(m.source)
		if label == "" {
			label = m.mount
		}
		p.addDevice(domain.Device{ID: devID, Category: "storage", DisplayName: m.mount + " (" + label + ")", Properties: props})
		p.addSensor(domain.Sensor{ID: devID + "/free.percent", DeviceID: devID, MetricKey: "free", Channel: "percent", Name: "Free Space " + m.mount, Unit: "%", Source: "statfs"})
		p.addSensor(domain.Sensor{ID: devID + "/free.bytes", DeviceID: devID, MetricKey: "free", Channel: "bytes", Name: "Free Bytes " + m.mount, Unit: "B", Source: "statfs"})
	}
	p.addCap("inventory.storage", domain.StatusOK, "")
}

func unescapeMount(s string) string {
	// /proc/self/mounts octal-escapes spaces and most punctuation.
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if v, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(v))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func (p *Provider) discoverNetwork() {
	entries, err := os.ReadDir(p.path("/sys/class/net"))
	if err != nil {
		status, reason := statusForErr(err)
		p.addCap("inventory.network", status, reason)
		return
	}
	var names []string
	for _, e := range entries {
		if e.Name() == "lo" {
			continue
		}
		names = append(names, e.Name())
	}
	if len(names) == 0 {
		p.addCap("inventory.network", domain.StatusUnavailable, "no non-loopback interfaces")
		return
	}
	sort.Strings(names)
	p.nics = names
	for _, nic := range names {
		devID := "linux:net:" + sanitize(nic)
		props := map[string]string{"interface": nic}
		if v := p.readTrim("/sys/class/net/" + nic + "/address"); v != "" {
			props["mac"] = v
		}
		if v := p.readTrim("/sys/class/net/" + nic + "/operstate"); v != "" {
			props["operState"] = v
		}
		if v := p.readTrim("/sys/class/net/" + nic + "/mtu"); v != "" {
			props["mtu"] = v
		}
		if v := p.readTrim("/sys/class/net/" + nic + "/device/driver"); v != "" {
			props["driver"] = filepath.Base(v)
		}
		p.addDevice(domain.Device{ID: devID, Category: "network", DisplayName: nic, Properties: props})
		p.addSensor(domain.Sensor{ID: devID + "/rx.bytes_per_sec", DeviceID: devID, MetricKey: "rx", Channel: "bytes_per_sec", Name: "RX " + nic, Unit: "B/s", Source: "/sys/class/net"})
		p.addSensor(domain.Sensor{ID: devID + "/tx.bytes_per_sec", DeviceID: devID, MetricKey: "tx", Channel: "bytes_per_sec", Name: "TX " + nic, Unit: "B/s", Source: "/sys/class/net"})
	}
	p.addCap("inventory.network", domain.StatusOK, "")
}

// hwmonMetric maps an hwmon attribute family to its normalized unit and scale.
// Kernel ABI: temps are millidegrees, voltages millivolts, power microwatts,
// current milliamps, fans revolutions per minute.
var hwmonMetric = map[string]struct {
	unit  string
	scale float64
}{
	"temp":  {"C", 1.0 / 1000},
	"fan":   {"RPM", 1},
	"in":    {"V", 1.0 / 1000},
	"power": {"W", 1.0 / 1_000_000},
	"curr":  {"A", 1.0 / 1000},
}

// hwmonCategory labels a chip so it lands in a sensible UI group. Names come
// from the kernel driver, e.g. "k10temp", "coretemp", "nvme", "amdgpu".
func hwmonCategory(name string) string {
	n := strings.ToLower(name)
	switch {
	case strings.Contains(n, "cpu"), strings.Contains(n, "coretemp"), strings.Contains(n, "k10temp"),
		strings.Contains(n, "zenpower"), strings.Contains(n, "k8temp"):
		return "cpu"
	case strings.Contains(n, "gpu"), strings.Contains(n, "amdgpu"), strings.Contains(n, "radeon"),
		strings.Contains(n, "nouveau"), strings.Contains(n, "i915"), strings.Contains(n, "xe"):
		return "gpu"
	case strings.Contains(n, "nvme"), strings.Contains(n, "drivetemp"), strings.Contains(n, "ssd"):
		return "storage"
	case strings.Contains(n, "battery"), n == "ac", strings.HasPrefix(n, "ac_"),
		strings.Contains(n, "power_supply"):
		return "power"
	case strings.Contains(n, "nct"), strings.Contains(n, "it87"), strings.Contains(n, "w83"),
		strings.Contains(n, "f718"), strings.Contains(n, "superio"):
		return "motherboard"
	}
	return "sensor"
}

func (p *Provider) discoverThermal() {
	chips, err := os.ReadDir(p.path("/sys/class/hwmon"))
	if err != nil {
		if os.IsNotExist(err) {
			p.addCap("sensors.hwmon", domain.StatusUnavailable, "/sys/class/hwmon not present")
		} else {
			status, reason := statusForErr(err)
			p.addCap("sensors.hwmon", status, reason)
		}
		p.discoverThermalZones()
		return
	}

	seenNames := map[string]int{}
	added := 0
	for _, chip := range chips {
		if added >= maxSensors {
			break
		}
		dir := "/sys/class/hwmon/" + chip.Name()
		name := p.readTrim(dir + "/name")
		if name == "" {
			name = chip.Name()
		}
		seenNames[name]++
		devID := "linux:hwmon:" + sanitize(name)
		if n := seenNames[name]; n > 1 {
			devID = fmt.Sprintf("%s_%d", devID, n)
		}
		deviceAdded := false
		for _, family := range []string{"temp", "fan", "in", "power", "curr"} {
			def := hwmonMetric[family]
			for i := 1; i <= 64 && added < maxSensors; i++ {
				base := fmt.Sprintf("%s%d", family, i)
				file := base + "_input"
				if _, err := os.Stat(p.path(dir + "/" + file)); err != nil {
					continue
				}
				display := p.readTrim(dir + "/" + base + "_label")
				if display == "" {
					display = strings.ToUpper(family) + " " + strconv.Itoa(i)
				}
				if !deviceAdded {
					p.addDevice(domain.Device{
						ID: devID, Category: hwmonCategory(name), DisplayName: name,
						Properties: map[string]string{"name": name, "path": dir},
					})
					deviceAdded = true
				}
				channel := strconv.Itoa(i)
				sensorID := devID + "/" + family + "." + channel
				if _, dup := p.files[sensorID]; dup {
					continue
				}
				p.files[sensorID] = readingSource{path: dir + "/" + file, scale: def.scale}
				p.addSensor(domain.Sensor{
					ID: sensorID, DeviceID: devID, MetricKey: family, Channel: channel,
					Name: display, Unit: def.unit, Source: "hwmon " + name,
				})
				added++
			}
		}
	}
	if added == 0 {
		p.addCap("sensors.hwmon", domain.StatusUnavailable, "no readable hwmon inputs")
	} else {
		p.addCap("sensors.hwmon", domain.StatusOK, "")
	}
	p.discoverThermalZones()
}

// discoverThermalZones exposes ACPI/SoC thermal zones. They are not CPU core
// temperatures and are labeled as zones so no false mapping reaches the UI.
func (p *Provider) discoverThermalZones() {
	entries, err := os.ReadDir(p.path("/sys/class/thermal"))
	if err != nil {
		return
	}
	added := 0
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), "thermal_zone") {
			continue
		}
		if len(p.files) >= maxSensors {
			break
		}
		dir := "/sys/class/thermal/" + e.Name()
		if _, err := os.Stat(p.path(dir + "/temp")); err != nil {
			continue
		}
		zoneType := p.readTrim(dir + "/type")
		if zoneType == "" {
			zoneType = e.Name()
		}
		sensorID := "linux:thermal:zone_" + sanitize(e.Name()) + "/temp.zone"
		devID := "linux:thermal:zone_" + sanitize(e.Name())
		p.addDevice(domain.Device{
			ID: devID, Category: "sensor", DisplayName: zoneType + " thermal zone",
			Properties: map[string]string{"type": zoneType},
		})
		p.files[sensorID] = readingSource{path: dir + "/temp", scale: 1.0 / 1000}
		p.addSensor(domain.Sensor{
			ID: sensorID, DeviceID: devID,
			MetricKey: "temp", Channel: "zone",
			Name: zoneType + " zone temp", Unit: "C", Source: "/sys/class/thermal " + zoneType,
		})
		added++
	}
	if added > 0 {
		p.addCap("sensors.thermal", domain.StatusOK, "")
	} else {
		p.addCap("sensors.thermal", domain.StatusUnavailable, "no readable thermal zones")
	}
}
