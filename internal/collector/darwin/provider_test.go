//go:build darwin

package darwin

import (
	"encoding/binary"
	"testing"
	"time"

	"kitsunehw/internal/domain"
)

func putTicks(dst []byte, width int, vals ...uint64) []byte {
	for i, v := range vals {
		if width == 4 {
			binary.LittleEndian.PutUint32(dst[i*4:], uint32(v))
			continue
		}
		binary.LittleEndian.PutUint64(dst[i*8:], v)
	}
	return dst
}

func TestParseCPTime64Bit(t *testing.T) {
	raw := putTicks(make([]byte, 5*8), 8, 10, 2, 5, 1, 80)
	got, err := parseCPTime(raw)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	want := cpuTicks{User: 10, Nice: 2, Sys: 5, Intr: 1, Idle: 80}
	if got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
}

func TestParseCPTime32Bit(t *testing.T) {
	raw := putTicks(make([]byte, 5*4), 4, 7, 1, 3, 0, 89)
	got, err := parseCPTime(raw)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if got.User != 7 || got.Idle != 89 || got.total() != 100 {
		t.Fatalf("got %+v", got)
	}
}

func TestParseCPTimeRejectsBadSizes(t *testing.T) {
	for _, raw := range [][]byte{nil, make([]byte, 3), make([]byte, 12), make([]byte, 30)} {
		if _, err := parseCPTime(raw); err == nil {
			t.Fatalf("accepted %d-byte kern.cp_time", len(raw))
		}
	}
}

func TestLoadPercent(t *testing.T) {
	prev := cpuTicks{User: 100, Sys: 0, Idle: 100}
	cur := cpuTicks{User: 150, Sys: 0, Idle: 150}
	load, ok := loadPercent(prev, cur)
	if !ok || load != 50 {
		t.Fatalf("load=%v ok=%v want 50", load, ok)
	}
	if _, ok := loadPercent(cur, cur); ok {
		t.Fatal("zero delta reported as a rate")
	}
	if _, ok := loadPercent(cur, prev); ok {
		t.Fatal("counter regression reported as a rate")
	}
}

func TestParseSysctlUint(t *testing.T) {
	if v, err := parseSysctlUint([]byte{0x2c, 0x01, 0, 0}); err != nil || v != 300 {
		t.Fatalf("v=%d err=%v", v, err)
	}
	eight := make([]byte, 8)
	binary.LittleEndian.PutUint64(eight, 128*1024*1024*1024) // 128 GiB
	if v, err := parseSysctlUint(eight); err != nil || v != 128*1024*1024*1024 {
		t.Fatalf("v=%d err=%v", v, err)
	}
	if _, err := parseSysctlUint(make([]byte, 2)); err == nil {
		t.Fatal("2-byte integer accepted")
	}
}

func TestUsedPercentClamps(t *testing.T) {
	cases := []struct {
		m    memInfo
		want float64
	}{
		{memInfo{TotalBytes: 0}, 0},
		{memInfo{TotalBytes: 100, AvailableBytes: 100}, 0},
		{memInfo{TotalBytes: 100, AvailableBytes: 25}, 75},
		{memInfo{TotalBytes: 100, AvailableBytes: 0}, 100},
		{memInfo{TotalBytes: 100, AvailableBytes: 250}, 0},
	}
	for _, c := range cases {
		if got := usedPercent(c.m); got != c.want {
			t.Fatalf("%+v -> %v want %v", c.m, got, c.want)
		}
	}
}

// Live smoke checks: real sysctl calls on a macOS host only. Nodes that the
// running kernel does not expose (kern.cp_time is gone on recent Apple Silicon
// releases) are skipped: the provider reports them as unsupported, no value.
func TestLiveSysctl(t *testing.T) {
	ticks, err := readCPTime()
	switch {
	case err != nil:
		t.Logf("kern.cp_time unavailable, collector reports unsupported: %v", err)
	case ticks.total() == 0:
		t.Logf("kern.cp_time returned zeros (deprecated node), collector reports unsupported")
	}
	mem, err := readMemory()
	if err != nil {
		t.Fatalf("readMemory: %v", err)
	}
	if mem.TotalBytes == 0 || mem.AvailableBytes > mem.TotalBytes {
		t.Fatalf("bad memory info %+v", mem)
	}
	up, err := uptimeSeconds(time.Now())
	if err != nil {
		t.Fatalf("uptime: %v", err)
	}
	if up == 0 {
		t.Fatal("uptime is 0")
	}
}

func TestDiscoverAndSample(t *testing.T) {
	p := New()
	res, err := p.Discover(t.Context())
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(res.Devices) == 0 || len(res.Sensors) == 0 {
		t.Fatalf("empty discovery: %+v", res)
	}
	for _, d := range res.Devices {
		if d.ID == "" || d.Category == "" {
			t.Fatalf("incomplete device %+v", d)
		}
	}
	for _, s := range res.Sensors {
		if s.ID == "" || s.DeviceID == "" || s.Unit == "" {
			t.Fatalf("incomplete sensor %+v", s)
		}
	}

	cpuLoad := false
	for _, c := range res.Capabilities {
		if c.ID == "sensors.cpu.load" {
			cpuLoad = c.Status == "ok"
		}
	}
	if !cpuLoad {
		t.Log("kern.cp_time unsupported on this kernel: skipping CPU load assertions")
	}

	first, err := p.Sample(t.Context(), nil)
	if err != nil {
		t.Fatalf("Sample: %v", err)
	}
	if len(first.Readings) == 0 {
		t.Fatal("no readings")
	}
	// First CPU sample is a baseline, never a fake value. A kernel without
	// kern.cp_time reports unsupported on every sample instead.
	for _, r := range first.Readings {
		if r.SensorID != "darwin:cpu:0/load.total" {
			continue
		}
		if r.Value != nil {
			t.Fatalf("first load reading %+v reported a value", r)
		}
		want := domain.StatusUnavailable
		if !cpuLoad {
			want = domain.StatusUnsupported
		}
		if r.Status != want {
			t.Fatalf("first load status %q want %q", r.Status, want)
		}
	}

	time.Sleep(100 * time.Millisecond)
	second, err := p.Sample(t.Context(), nil)
	if err != nil {
		t.Fatalf("Sample: %v", err)
	}
	var sawLoad bool
	for _, r := range second.Readings {
		if r.SensorID == "darwin:cpu:0/load.total" && r.Value != nil {
			sawLoad = true
			if *r.Value < 0 || *r.Value > 100 {
				t.Fatalf("load out of range: %v", *r.Value)
			}
		}
		if r.Sequence != 2 {
			t.Fatalf("sequence %d on second sample", r.Sequence)
		}
	}
	if cpuLoad && !sawLoad {
		t.Fatal("second sample had no CPU load reading")
	}
}

func TestSampleFiltersIDs(t *testing.T) {
	p := New()
	batch, err := p.Sample(t.Context(), []string{"darwin:system:0/uptime.seconds"})
	if err != nil {
		t.Fatalf("Sample: %v", err)
	}
	if len(batch.Readings) != 1 || batch.Readings[0].SensorID != "darwin:system:0/uptime.seconds" {
		t.Fatalf("readings=%+v", batch.Readings)
	}
}
