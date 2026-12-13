package report

import (
	"bytes"
	"strings"
	"testing"

	"kitsunehw/internal/domain"
)

func TestRedactRemovesSensitiveKeys(t *testing.T) {
	in := map[string]string{"serial": "ABC123", "mac": "00:11:22:33:44:55", "model": "X1"}
	out := Redact(in)
	if _, ok := out["serial"]; ok {
		t.Fatal("serial not redacted")
	}
	if _, ok := out["mac"]; ok {
		t.Fatal("mac not redacted")
	}
	if out["model"] != "X1" {
		t.Fatal("non-sensitive key lost")
	}
	if in["serial"] != "ABC123" {
		t.Fatal("source map mutated")
	}
}

func TestCSVFormulaEscaped(t *testing.T) {
	inv := Inventory{Sensors: []SensorReport{{ID: "s", Name: "=cmd|calc", Status: "ok"}}}
	var buf bytes.Buffer
	if err := WriteCSVWide(&buf, inv); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "'=cmd|calc") {
		t.Fatalf("formula prefix not escaped: %q", buf.String())
	}
}

func TestCSVMissingValueIsEmpty(t *testing.T) {
	inv := Inventory{Sensors: []SensorReport{{ID: "s", Name: "n", Unit: "%", Status: string(domain.StatusUnavailable)}}}
	var buf bytes.Buffer
	if err := WriteCSVWide(&buf, inv); err != nil {
		t.Fatal(err)
	}
	line := strings.Split(strings.TrimSpace(buf.String()), "\n")[1]
	fields := strings.Split(line, ",")
	if fields[4] != "" {
		t.Fatalf("missing value rendered as %q, want empty", fields[4])
	}
}

// Device strings come from firmware and must not be able to inject markup into
// the exported HTML report.
func TestHTMLReportEscapesDeviceStrings(t *testing.T) {
	inv := Inventory{
		Devices: []domain.Device{{ID: "d", Category: "cpu", DisplayName: "<script>alert(1)</script>",
			Properties: map[string]string{"model": `"><img src=x onerror=alert(1)>`}}},
		Sensors: []SensorReport{{ID: "s", Name: "<b>x</b>", Unit: "%", Status: "ok"}},
	}
	var buf bytes.Buffer
	if err := WriteHTML(&buf, inv); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "<script>") || strings.Contains(buf.String(), "<b>x</b>") {
		t.Fatal("raw markup reached the report")
	}
	if !strings.Contains(buf.String(), "&lt;script&gt;") {
		t.Fatal("expected escaped script text")
	}
}
