//go:build windows

package windows

import "testing"

func TestParseEngineInstance(t *testing.T) {
	cases := []struct {
		name   string
		ok     bool
		luid   uint64
		phys   uint32
		engine string
	}{
		{"pid_10532_luid_0x00000000_0x00010646_phys_0_eng_0_engtype_3D", true, 0x10646, 0, "3D"},
		{"pid_4_luid_0x00000000_0x00010646_phys_0_eng_1_engtype_Video Decode", true, 0x10646, 0, "Video Decode"},
		{"pid_4_luid_0x00000000_0x00010646_phys_0_eng_1_engtype_Video Decode 1", true, 0x10646, 0, "Video Decode"},
		{"pid_4_luid_0x00000000_0x00012842_phys_1_eng_0_engtype_Copy", true, 0x12842, 1, "Copy"},
		{"pid_4_luid_0x00000000_0x00010646_phys_0_eng_0", false, 0, 0, ""},
		{"luid_0x00000000_0x00010646_engtype_3D", false, 0, 0, ""},
		{"garbage", false, 0, 0, ""},
	}
	for _, c := range cases {
		got, ok := parseEngineInstance(c.name)
		if ok != c.ok {
			t.Fatalf("%q: ok=%v want %v", c.name, ok, c.ok)
		}
		if !ok {
			continue
		}
		if got.luid != c.luid || got.phys != c.phys || got.engine != c.engine {
			t.Fatalf("%q: got luid=0x%x phys=%d engine=%q", c.name, got.luid, got.phys, got.engine)
		}
	}
}

func TestParseMemoryInstance(t *testing.T) {
	cases := []struct {
		name string
		ok   bool
		luid uint64
		phys uint32
	}{
		{"luid_0x00000000_0x00010646_phys_0", true, 0x10646, 0},
		{"luid_0x00000000_0x00012842_phys_1", true, 0x12842, 1},
		{"luid_0x00000000_0x00010646", false, 0, 0},
		{"", false, 0, 0},
	}
	for _, c := range cases {
		got, ok := parseMemoryInstance(c.name)
		if ok != c.ok {
			t.Fatalf("%q: ok=%v want %v", c.name, ok, c.ok)
		}
		if ok && (got.luid != c.luid || got.phys != c.phys) {
			t.Fatalf("%q: got luid=0x%x phys=%d", c.name, got.luid, got.phys)
		}
	}
}

func TestNormalizeEngineType(t *testing.T) {
	cases := map[string]string{
		"3D":              "3D",
		"Video Decode":    "Video Decode",
		"Video Decode 1":  "Video Decode",
		"Video Decode 12": "Video Decode",
		"  Copy  ":        "Copy",
		"":                "",
	}
	for in, want := range cases {
		if got := normalizeEngineType(in); got != want {
			t.Fatalf("%q -> %q want %q", in, got, want)
		}
	}
	if got := engineChannel("High Priority 3D"); got != "high-priority-3d" {
		t.Fatalf("engineChannel = %q", got)
	}
}

func TestAggregateGPUUtilization(t *testing.T) {
	byEngine, total := aggregateGPUUtilization([]pdhUtilSample{
		{luid: 1, engine: "3D", value: 40},
		{luid: 1, engine: "3D", value: 30},   // second process on same engine sums
		{luid: 1, engine: "Copy", value: 80}, // parallel engine, separate
		{luid: 1, engine: "Video Decode", value: -5},
		{luid: 2, engine: "3D", value: 160}, // clamps to 100
		{luid: 3, engine: "", value: 50},    // dropped, no engine name
	})
	if got := byEngine[1]["3D"]; got != 70 {
		t.Fatalf("luid1 3D = %v want 70", got)
	}
	if got := byEngine[1]["Video Decode"]; got != 0 {
		t.Fatalf("negative clamps to 0, got %v", got)
	}
	if got := total[1]; got != 80 {
		t.Fatalf("luid1 total = %v want busiest engine 80", got)
	}
	if got := total[2]; got != 100 {
		t.Fatalf("luid2 total = %v want clamped 100", got)
	}
	if _, ok := byEngine[3]; ok {
		t.Fatal("empty engine name should be dropped")
	}
}

func TestParseMatchingDeviceID(t *testing.T) {
	ids, ok := parseMatchingDeviceID(`PCI\VEN_1002&DEV_1636&SUBSYS_508217AA&REV_D3`)
	if !ok {
		t.Fatal("expected ok")
	}
	if ids.vendorID != 0x1002 || ids.deviceID != 0x1636 || ids.subSysID != 0x508217AA || ids.revision != 0xD3 {
		t.Fatalf("got %+v", ids)
	}
	if _, ok := parseMatchingDeviceID("ACPI\\FOO"); ok {
		t.Fatal("non-PCI id should not parse")
	}
	if _, ok := parseMatchingDeviceID(`PCI\VEN_1002`); ok {
		t.Fatal("missing DEV should not parse")
	}
}

func TestMatchAdapters(t *testing.T) {
	adapters := []gpuAdapter{
		{props: map[string]string{"pnpId": `PCI\VEN_1002&DEV_1636&SUBSYS_508217AA&REV_D3`}},
		{props: map[string]string{"pnpId": `PCI\VEN_10DE&DEV_2504&SUBSYS_88881043&REV_A1`}},
		{props: map[string]string{"pnpId": `PCI\VEN_8086&DEV_9999&SUBSYS_00000000`}}, // no DXGI match
	}
	dxgi := []dxgiAdapter{
		{luid: 0xA, desc: dxgiAdapterDesc{VendorID: 0x1002, DeviceID: 0x1636, SubSysID: 0x508217AA, Revision: 0xD3}},
		{luid: 0xB, desc: dxgiAdapterDesc{VendorID: 0x10DE, DeviceID: 0x2504, SubSysID: 0x88881043, Revision: 0xA1}},
	}
	got := matchAdapters(adapters, dxgi)
	if got["win:gpu:0"].luid != 0xA {
		t.Fatalf("win:gpu:0 = 0x%x", got["win:gpu:0"].luid)
	}
	if got["win:gpu:1"].luid != 0xB {
		t.Fatalf("win:gpu:1 = 0x%x", got["win:gpu:1"].luid)
	}
	if _, ok := got["win:gpu:2"]; ok {
		t.Fatal("unmatched adapter must be dropped, not guessed")
	}

	// Same VEN/DEV twice: SUBSYS tiebreak picks the right one.
	dupAdapters := []gpuAdapter{
		{props: map[string]string{"pnpId": `PCI\VEN_1002&DEV_1636&SUBSYS_11111111&REV_D3`}},
		{props: map[string]string{"pnpId": `PCI\VEN_1002&DEV_1636&SUBSYS_22222222&REV_D3`}},
	}
	dupDXGI := []dxgiAdapter{
		{luid: 0xC, desc: dxgiAdapterDesc{VendorID: 0x1002, DeviceID: 0x1636, SubSysID: 0x22222222, Revision: 0xD3}},
		{luid: 0xD, desc: dxgiAdapterDesc{VendorID: 0x1002, DeviceID: 0x1636, SubSysID: 0x11111111, Revision: 0xD3}},
	}
	dup := matchAdapters(dupAdapters, dupDXGI)
	if dup["win:gpu:0"].luid != 0xD || dup["win:gpu:1"].luid != 0xC {
		t.Fatalf("subsys tiebreak wrong: %+v", dup)
	}

	// Same VEN/DEV, no SUBSYS distinction -> ambiguous, dropped.
	ambAdapters := []gpuAdapter{{props: map[string]string{"pnpId": `PCI\VEN_1002&DEV_1636`}}}
	ambDXGI := []dxgiAdapter{
		{luid: 0xE, desc: dxgiAdapterDesc{VendorID: 0x1002, DeviceID: 0x1636}},
		{luid: 0xF, desc: dxgiAdapterDesc{VendorID: 0x1002, DeviceID: 0x1636}},
	}
	if _, ok := matchAdapters(ambAdapters, ambDXGI)["win:gpu:0"]; ok {
		t.Fatal("ambiguous match must be dropped")
	}
}
