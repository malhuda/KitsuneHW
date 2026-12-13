//go:build windows

package lhm

import (
	"context"
	"strings"
	"testing"
	"time"

	ole "github.com/go-ole/go-ole"

	"kitsunehw/internal/domain"
)

// fixtureRows mirrors a real LibreHardwareMonitor 0.9.4 namespace: Parent is the
// parent hardware identifier, not a display name.
func fixtureRows() []sensorRow {
	return []sensorRow{
		{Identifier: "/amdcpu/0/temperature/2", Name: "Core (Tctl/Tdie)", Parent: "/amdcpu/0", Value: 61.5},
		{Identifier: "/amdcpu/0/load/0", Name: "CPU Total", Parent: "/amdcpu/0", Value: 23},
		{Identifier: "/lpc/nct6798d/fan/1", Name: "Fan #2", Parent: "/lpc/nct6798d", Value: 1180},
		{Identifier: "/lpc/nct6798d/voltage/3", Name: "Vcore", Parent: "/lpc/nct6798d", Value: 1.088},
		{Identifier: "/gpu-nvidia/0/power/0", Name: "GPU Power", Parent: "/gpu-nvidia/0", Value: 34.2},
		{Identifier: "/gpu-nvidia/0/temperature/0", Name: "GPU Core", Parent: "/gpu-nvidia/0", Value: 47},
	}
}

func fixtureNames() map[string]string {
	return map[string]string{
		"/amdcpu/0":     "AMD Ryzen 5 PRO 4650U",
		"/lpc/nct6798d": "Nuvoton NCT6798D",
		"/gpu-nvidia/0": "NVIDIA GeForce GTX 1650",
	}
}

func newTestProvider(rows []sensorRow, err error) (*Provider, *int) {
	calls := 0
	p := New()
	p.readRows = func(time.Duration) ([]sensorRow, error) {
		calls++
		return rows, err
	}
	p.readNames = func(time.Duration) (map[string]string, error) { return fixtureNames(), nil }
	return p, &calls
}

func TestDiscoverMapsSupportedSensorTypes(t *testing.T) {
	p, _ := newTestProvider(fixtureRows(), nil)
	got, err := p.Discover(context.Background())
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}

	if len(got.Devices) != 3 {
		t.Fatalf("devices = %d, want 3: %+v", len(got.Devices), got.Devices)
	}
	byID := map[string]domain.Device{}
	for _, d := range got.Devices {
		byID[d.ID] = d
	}
	cpu, ok := byID["lhm:amdcpu:0"]
	if !ok || cpu.Category != "cpu" || cpu.DisplayName != "AMD Ryzen 5 PRO 4650U" {
		t.Fatalf("cpu device = %+v", cpu)
	}
	if gpu, ok := byID["lhm:gpu-nvidia:0"]; !ok || gpu.Category != "gpu" || gpu.DisplayName != "NVIDIA GeForce GTX 1650" {
		t.Fatalf("gpu device = %+v", gpu)
	}
	if mb := byID["lhm:lpc:nct6798d"]; mb.Category != "motherboard" {
		t.Fatalf("motherboard device = %+v", mb)
	}

	want := map[string]string{
		"lhm:amdcpu:0/temp.2":        "C",
		"lhm:lpc:nct6798d/fan.1":     "RPM",
		"lhm:lpc:nct6798d/voltage.3": "V",
		"lhm:gpu-nvidia:0/power.0":   "W",
		"lhm:gpu-nvidia:0/temp.0":    "C",
	}
	if len(got.Sensors) != len(want) {
		t.Fatalf("sensors = %d, want %d: %+v", len(got.Sensors), len(want), got.Sensors)
	}
	for _, s := range got.Sensors {
		if want[s.ID] != s.Unit {
			t.Errorf("sensor %q unit = %q, want %q", s.ID, s.Unit, want[s.ID])
		}
		if s.Source != source {
			t.Errorf("sensor %q source = %q", s.ID, s.Source)
		}
	}

	caps := map[string]domain.Capability{}
	for _, c := range got.Capabilities {
		caps[c.ID] = c
	}
	if caps["lhm.wmi"].Status != domain.StatusOK || caps["lhm.sensors"].Status != domain.StatusOK {
		t.Fatalf("capabilities = %+v", got.Capabilities)
	}
}

func TestSampleReadsCurrentValues(t *testing.T) {
	p, _ := newTestProvider(fixtureRows(), nil)
	batch, err := p.Sample(context.Background(), nil)
	if err != nil {
		t.Fatalf("Sample: %v", err)
	}
	if len(batch.Readings) != 5 {
		t.Fatalf("readings = %d, want 5", len(batch.Readings))
	}
	values := map[string]float64{}
	for _, r := range batch.Readings {
		if r.Status != domain.StatusOK || r.Value == nil {
			t.Fatalf("reading %q = %+v", r.SensorID, r)
		}
		values[r.SensorID] = *r.Value
	}
	if values["lhm:lpc:nct6798d/fan.1"] != 1180 || values["lhm:gpu-nvidia:0/power.0"] != 34.2 {
		t.Fatalf("values = %+v", values)
	}

	// LibreHardwareMonitor publishes 0 when a sensor has no reading; a zero
	// temperature must come through as unavailable, not as 0 C.
	zero := fixtureRows()
	zero[0].Value = 0
	pzero, _ := newTestProvider(zero, nil)
	if _, err := pzero.Discover(context.Background()); err != nil {
		t.Fatalf("Discover: %v", err)
	}
	zbatch, err := pzero.Sample(context.Background(), []string{"lhm:amdcpu:0/temp.2"})
	if err != nil {
		t.Fatalf("Sample: %v", err)
	}
	if len(zbatch.Readings) != 1 || zbatch.Readings[0].Value != nil || zbatch.Readings[0].Status != domain.StatusUnavailable {
		t.Fatalf("zero temperature reading = %+v", zbatch.Readings)
	}

	filtered, err := p.Sample(context.Background(), []string{"lhm:amdcpu:0/temp.2"})
	if err != nil {
		t.Fatalf("Sample: %v", err)
	}
	if len(filtered.Readings) != 1 || filtered.Readings[0].SensorID != "lhm:amdcpu:0/temp.2" {
		t.Fatalf("filtered = %+v", filtered.Readings)
	}
}

func TestSampleCachesWithinRefreshPeriod(t *testing.T) {
	p, calls := newTestProvider(fixtureRows(), nil)
	for i := 0; i < 3; i++ {
		if _, err := p.Sample(context.Background(), nil); err != nil {
			t.Fatalf("Sample: %v", err)
		}
	}
	if *calls != 1 {
		t.Fatalf("query calls = %d, want 1", *calls)
	}
}

func TestMissingNamespaceIsUnavailable(t *testing.T) {
	p, _ := newTestProvider(nil, ole.NewError(0x8004100E))
	got, err := p.Discover(context.Background())
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(got.Sensors) != 0 || len(got.Devices) != 0 {
		t.Fatalf("expected empty discovery, got %+v", got)
	}
	for _, c := range got.Capabilities {
		if c.Status != domain.StatusUnavailable {
			t.Fatalf("capability %q = %q, want unavailable", c.ID, c.Status)
		}
		if !strings.Contains(c.Reason, "0.9.4") {
			t.Errorf("reason %q should name the supported LibreHardwareMonitor versions", c.Reason)
		}
	}
}

func TestReachableNamespaceWithoutMappedSensorsIsUnsupported(t *testing.T) {
	p, _ := newTestProvider([]sensorRow{
		{Identifier: "/amdcpu/0/load/0", Name: "CPU Total", Parent: "/amdcpu/0", Value: 23},
	}, nil)
	got, err := p.Discover(context.Background())
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	caps := map[string]domain.Capability{}
	for _, c := range got.Capabilities {
		caps[c.ID] = c
	}
	if caps["lhm.wmi"].Status != domain.StatusOK || caps["lhm.sensors"].Status != domain.StatusUnsupported {
		t.Fatalf("capabilities = %+v", got.Capabilities)
	}
}

func TestDeviceNameFallsBackToPath(t *testing.T) {
	p, _ := newTestProvider(fixtureRows(), nil)
	p.readNames = func(time.Duration) (map[string]string, error) { return nil, ole.NewError(0x80041010) }
	got, err := p.Discover(context.Background())
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(got.Sensors) == 0 {
		t.Fatal("name lookup failure must not drop readings")
	}
	for _, d := range got.Devices {
		if d.DisplayName == "" {
			t.Fatalf("device %q has no display name", d.ID)
		}
	}
}

func TestTimeoutHaltsPolling(t *testing.T) {
	p, calls := newTestProvider(nil, errTimeout)
	got, err := p.Discover(context.Background())
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	for _, c := range got.Capabilities {
		if c.Status != domain.StatusError {
			t.Fatalf("capability %q = %q, want error", c.ID, c.Status)
		}
	}
	if _, err := p.Sample(context.Background(), nil); err != nil {
		t.Fatalf("Sample: %v", err)
	}
	if *calls != 1 {
		t.Fatalf("query calls = %d, want 1 after timeout", *calls)
	}
}
