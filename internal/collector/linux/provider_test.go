//go:build linux

package linux

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"kitsunehw/internal/domain"
)

// fixture writes a minimal procfs/sysfs tree and points the provider at it.
type fixture struct {
	t    *testing.T
	root string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	return &fixture{t: t, root: t.TempDir()}
}

func (f *fixture) write(rel, content string) {
	f.t.Helper()
	path := filepath.Join(f.root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		f.t.Fatalf("write %s: %v", path, err)
	}
}

func (f *fixture) provider() *Provider {
	p := New()
	p.root = f.root
	return p
}

func (f *fixture) standard() *Provider {
	f.write("/proc/stat", `cpu  100 0 100 800 0 0 0 0 0 0
cpu0 50 0 50 400 0 0 0 0 0 0
cpu1 50 0 50 400 0 0 0 0 0 0
intr 1
`)
	f.write("/proc/meminfo", `MemTotal:       16000000 kB
MemFree:         4000000 kB
MemAvailable:    8000000 kB
Buffers:         1000000 kB
`)
	f.write("/proc/uptime", "12345.67 8901.23\n")
	f.write("/proc/cpuinfo", `processor	: 0
model name	: Test CPU
vendor_id	: GenuineTest
cpu MHz		: 2400.000
processor	: 1
cpu MHz		: 2400.000
`)
	f.write("/proc/self/mounts", `/dev/sda1 / ext4 rw 0 0
proc /proc proc rw 0 0
/dev/sdb1 /home ext4 rw 0 0
`)
	f.write("/sys/devices/system/cpu/cpu0/cpufreq/scaling_cur_freq", "1200000\n")
	f.write("/sys/devices/system/cpu/cpu0/cpufreq/cpuinfo_max_freq", "3600000\n")
	f.write("/sys/devices/system/cpu/cpu1/cpufreq/scaling_cur_freq", "2400000\n")
	f.write("/sys/devices/system/cpu/cpu1/cpufreq/cpuinfo_max_freq", "3600000\n")
	f.write("/etc/os-release", "PRETTY_NAME=\"Test Linux 1\"\nID=test\nVERSION_ID=\"1\"\n")
	f.write("/sys/class/dmi/id/board_vendor", "Test Board Co\n")
	f.write("/sys/class/dmi/id/board_name", "TB-1\n")
	f.write("/sys/class/net/lo/statistics/rx_bytes", "1\n")
	f.write("/sys/class/net/lo/statistics/tx_bytes", "1\n")
	f.write("/sys/class/net/eth0/address", "00:11:22:33:44:55\n")
	f.write("/sys/class/net/eth0/operstate", "up\n")
	f.write("/sys/class/net/eth0/mtu", "1500\n")
	f.write("/sys/class/net/eth0/statistics/rx_bytes", "1000\n")
	f.write("/sys/class/net/eth0/statistics/tx_bytes", "2000\n")
	f.write("/sys/class/hwmon/hwmon0/name", "testchip\n")
	f.write("/sys/class/hwmon/hwmon0/temp1_input", "42500\n")
	f.write("/sys/class/hwmon/hwmon0/temp1_label", "Package\n")
	f.write("/sys/class/hwmon/hwmon0/fan1_input", "1200\n")
	f.write("/sys/class/thermal/thermal_zone0/type", "acpitz\n")
	f.write("/sys/class/thermal/thermal_zone0/temp", "38000\n")
	return f.provider()
}

func sensorsByID(res domain.DiscoveryResult) map[string]domain.Sensor {
	m := map[string]domain.Sensor{}
	for _, s := range res.Sensors {
		m[s.ID] = s
	}
	return m
}

func capsByID(res domain.DiscoveryResult) map[string]domain.Capability {
	m := map[string]domain.Capability{}
	for _, c := range res.Capabilities {
		m[c.ID] = c
	}
	return m
}

func TestDiscoverOnFixture(t *testing.T) {
	p := newFixture(t).standard()
	res, err := p.Discover(context.Background())
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	sensors := sensorsByID(res)
	for _, want := range []string{
		"linux:cpu:0/load.total",
		"linux:cpu:0/load.core0",
		"linux:cpu:0/clock.core1",
		"linux:cpu:0/clock.max",
		"linux:mem:0/used.percent",
		"linux:system:0/uptime.seconds",
		"linux:hwmon:testchip/temp.1",
		"linux:hwmon:testchip/fan.1",
	} {
		if _, ok := sensors[want]; !ok {
			t.Errorf("missing sensor %q", want)
		}
	}
	if s := sensors["linux:hwmon:testchip/temp.1"]; s.Unit != "C" || s.Name != "Package" {
		t.Errorf("hwmon temp sensor = %+v", s)
	}
	if s := sensors["linux:net:eth0/rx.bytes_per_sec"]; s.Unit != "B/s" {
		t.Errorf("net sensor = %+v", s)
	}

	caps := capsByID(res)
	for _, want := range []string{"cpu.load", "cpu.clock", "memory", "inventory.storage", "inventory.network", "sensors.hwmon"} {
		if caps[want].Status != domain.StatusOK {
			t.Errorf("capability %q = %q (%s), want ok", want, caps[want].Status, caps[want].Reason)
		}
	}

	byID := map[string]domain.Device{}
	for _, d := range res.Devices {
		byID[d.ID] = d
	}
	if d := byID["linux:cpu:0"]; d.DisplayName != "Test CPU" || d.Properties["logicalProcessors"] != "2" {
		t.Errorf("cpu device = %+v", d)
	}
	if d := byID["linux:os:0"]; d.DisplayName != "Test Linux 1" {
		t.Errorf("os device = %+v", d)
	}
	if d := byID["linux:board:0"]; d.Properties["baseboardProduct"] != "TB-1" {
		t.Errorf("board device = %+v", d)
	}
	storage := 0
	for _, d := range res.Devices {
		if d.Category == "storage" {
			storage++
		}
	}
	if storage != 2 {
		t.Errorf("storage devices = %d, want 2 (proc must be skipped)", storage)
	}
}

func TestSampleCPULoadNeedsBaseline(t *testing.T) {
	f := newFixture(t)
	p := f.standard()
	if _, err := p.Discover(context.Background()); err != nil {
		t.Fatalf("Discover: %v", err)
	}

	first, err := p.Sample(context.Background(), nil)
	if err != nil {
		t.Fatalf("Sample 1: %v", err)
	}
	for _, r := range first.Readings {
		if r.SensorID == "linux:cpu:0/load.total" {
			if r.Value != nil || r.Status != domain.StatusUnavailable {
				t.Fatalf("first load reading = %+v, want unavailable", r)
			}
		}
	}

	// 200 ticks more total, 180 of them idle: 10% busy overall.
	f.write("/proc/stat", `cpu  120 0 100 980 0 0 0 0 0 0
cpu0 60 0 50 490 0 0 0 0 0 0
cpu1 60 0 50 490 0 0 0 0 0 0
`)
	second, err := p.Sample(context.Background(), nil)
	if err != nil {
		t.Fatalf("Sample 2: %v", err)
	}
	total := findReading(t, second, "linux:cpu:0/load.total")
	core0 := findReading(t, second, "linux:cpu:0/load.core0")
	if total.Status != domain.StatusOK || total.Value == nil || *total.Value < 9.9 || *total.Value > 10.1 {
		t.Fatalf("total load = %+v, want ~10%%", total)
	}
	if core0.Status != domain.StatusOK {
		t.Fatalf("core0 load = %+v", core0)
	}
}

func TestCounterResetIsUnavailable(t *testing.T) {
	f := newFixture(t)
	p := f.standard()
	if _, err := p.Discover(context.Background()); err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if _, err := p.Sample(context.Background(), nil); err != nil {
		t.Fatalf("Sample 1: %v", err)
	}
	f.write("/proc/stat", `cpu  10 0 10 80 0 0 0 0 0 0
cpu0 5 0 5 40 0 0 0 0 0 0
cpu1 5 0 5 40 0 0 0 0 0 0
`)
	batch, err := p.Sample(context.Background(), nil)
	if err != nil {
		t.Fatalf("Sample 2: %v", err)
	}
	r := findReading(t, batch, "linux:cpu:0/load.total")
	if r.Value != nil || r.Status != domain.StatusUnavailable {
		t.Fatalf("post-reset load = %+v, want unavailable", r)
	}
}

func TestHwmonUnitsNormalized(t *testing.T) {
	f := newFixture(t)
	p := f.standard()
	if _, err := p.Discover(context.Background()); err != nil {
		t.Fatalf("Discover: %v", err)
	}
	batch, err := p.Sample(context.Background(), nil)
	if err != nil {
		t.Fatalf("Sample: %v", err)
	}
	temp := findReading(t, batch, "linux:hwmon:testchip/temp.1")
	if temp.Value == nil || *temp.Value != 42.5 || temp.Unit != "C" {
		t.Fatalf("temp reading = %+v, want 42.5 C", temp)
	}
	fan := findReading(t, batch, "linux:hwmon:testchip/fan.1")
	if fan.Value == nil || *fan.Value != 1200 || fan.Unit != "RPM" {
		t.Fatalf("fan reading = %+v", fan)
	}
	zone := findReading(t, batch, "linux:thermal:zone_thermal_zone0/temp.zone")
	if zone.Value == nil || *zone.Value != 38 {
		t.Fatalf("thermal zone = %+v", zone)
	}
}

func TestMemoryAndUptime(t *testing.T) {
	f := newFixture(t)
	p := f.standard()
	if _, err := p.Discover(context.Background()); err != nil {
		t.Fatalf("Discover: %v", err)
	}
	batch, err := p.Sample(context.Background(), nil)
	if err != nil {
		t.Fatalf("Sample: %v", err)
	}
	used := findReading(t, batch, "linux:mem:0/used.percent")
	// MemAvailable 8 GiB of 16 GiB total -> 50% used.
	if used.Value == nil || *used.Value != 50 {
		t.Fatalf("used = %+v", used)
	}
	avail := findReading(t, batch, "linux:mem:0/available.bytes")
	if avail.Value == nil || *avail.Value != 8000000*1024 {
		t.Fatalf("available = %+v", avail)
	}
	up := findReading(t, batch, "linux:system:0/uptime.seconds")
	if up.Value == nil || *up.Value != 12345.67 {
		t.Fatalf("uptime = %+v", up)
	}
}

func TestMissingFilesAreUnavailableNotZero(t *testing.T) {
	p := New() // empty root: nothing readable
	p.root = t.TempDir()
	res, err := p.Discover(context.Background())
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	for _, c := range res.Capabilities {
		if c.ID == "sensors.hwmon" && c.Status == domain.StatusOK {
			t.Fatalf("hwmon reported ok without a tree")
		}
	}
	batch, err := p.Sample(context.Background(), nil)
	if err != nil {
		t.Fatalf("Sample: %v", err)
	}
	for _, r := range batch.Readings {
		if r.Value != nil {
			t.Fatalf("reading %q has a value without any source: %+v", r.SensorID, r)
		}
	}
	up := findReading(t, batch, "linux:system:0/uptime.seconds")
	if up.Status != domain.StatusUnavailable {
		t.Fatalf("uptime = %+v, want unavailable", up)
	}
}

func TestCPUFreqFallbackToCPUInfo(t *testing.T) {
	f := newFixture(t)
	f.write("/sys/devices/system/cpu/cpu0/online", "1\n")
	f.write("/proc/cpuinfo", "processor\t: 0\ncpu MHz\t\t: 2400.000\n")
	p := f.provider()
	if _, err := p.Discover(context.Background()); err != nil {
		t.Fatalf("Discover: %v", err)
	}
	res, _ := p.Discover(context.Background())
	batch, err := p.Sample(context.Background(), nil)
	if err != nil {
		t.Fatalf("Sample: %v", err)
	}
	clock := findReading(t, batch, "linux:cpu:0/clock.core0")
	if clock.Value == nil || *clock.Value != 2400 {
		t.Fatalf("fallback clock = %+v, want 2400 MHz from /proc/cpuinfo", clock)
	}
	if c := capsByID(res)["cpu.clock"]; c.Status != domain.StatusOK {
		t.Fatalf("cpu.clock = %+v", c)
	}
}

func findReading(t *testing.T, batch domain.SampleBatch, sensorID string) domain.Reading {
	t.Helper()
	for _, r := range batch.Readings {
		if r.SensorID == sensorID {
			return r
		}
	}
	t.Fatalf("reading %q missing from batch (%d readings)", sensorID, len(batch.Readings))
	return domain.Reading{}
}
