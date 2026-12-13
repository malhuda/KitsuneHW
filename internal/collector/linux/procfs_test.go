//go:build linux

package linux

import "testing"

func TestParseCPUStatHandlesFieldCounts(t *testing.T) {
	for _, in := range []string{
		"cpu  100 0 100 800 0 0 0 0 0 0\ncpu0 100 0 100 800 0 0 0 0 0 0\n",
		"cpu  100 0 100 800\ncpu0 100 0 100 800\n",
		"cpu 100 0 100 800 5 2 1 7 0 0\n",
	} {
		agg, cores, err := parseCPUStat(in)
		if err != nil {
			t.Fatalf("parseCPUStat(%q): %v", in, err)
		}
		if len(cores) > 1 || agg.total == 0 {
			t.Fatalf("parseCPUStat(%q) = %+v %+v", in, agg, cores)
		}
	}
}

func TestParseCPUStatRejectsGarbage(t *testing.T) {
	if _, _, err := parseCPUStat("intr 1\nctxt 2\n"); err == nil {
		t.Fatal("missing cpu line must be an error")
	}
}

func TestParseMemInfo(t *testing.T) {
	m := parseMemInfo("MemTotal: 1024 kB\nMemAvailable: 512 kB\nHugePages: 0\n")
	if m["MemTotal"] != 1024 || m["MemAvailable"] != 512 {
		t.Fatalf("parseMemInfo = %+v", m)
	}
}

func TestParseNumberRejectsNaN(t *testing.T) {
	if v, ok := parseNumber("42500"); !ok || v != 42500 {
		t.Fatalf("parseNumber(42500) = %v %t", v, ok)
	}
	for _, bad := range []string{"nan", "inf", "", "abc"} {
		if _, ok := parseNumber(bad); ok {
			t.Errorf("parseNumber(%q) accepted a bad value", bad)
		}
	}
}

func TestUnescapeMount(t *testing.T) {
	if got := unescapeMount(`/media/My\040Disk`); got != "/media/My Disk" {
		t.Fatalf("unescapeMount = %q", got)
	}
}

func TestSanitizeSensorIDComponent(t *testing.T) {
	if got := sanitize("eth0.100@host"); got != "eth0.100_host" {
		t.Fatalf("sanitize = %q", got)
	}
}
