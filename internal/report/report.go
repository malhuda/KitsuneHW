// Package report builds inventory and reading exports. Default output is
// privacy-preserving: serial numbers, MAC/IP addresses and hostnames are
// redacted unless the caller opts in.
package report

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"kitsunehw/internal/app"
	"kitsunehw/internal/domain"
)

var sensitiveKeys = map[string]bool{
	"serial": true, "serialNumber": true, "mac": true, "ip": true,
	"hostname": true, "ipAddress": true, "uuid": true,
}

// Redact returns a copy of properties with sensitive keys removed.
func Redact(props map[string]string) map[string]string {
	out := make(map[string]string, len(props))
	for k, v := range props {
		if sensitiveKeys[k] {
			continue
		}
		out[k] = v
	}
	return out
}

// Inventory is the JSON report shape.
type Inventory struct {
	SchemaVersion int             `json:"schemaVersion"`
	GeneratedAt   time.Time       `json:"generatedAt"`
	Redacted      bool            `json:"redacted"`
	Devices       []domain.Device `json:"devices"`
	Sensors       []SensorReport  `json:"sensors"`
}

type SensorReport struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Unit    string     `json:"unit"`
	Source  string     `json:"source"`
	Value   *float64   `json:"value"`
	Status  string     `json:"status"`
	Reason  string     `json:"reason,omitempty"`
	Min     *float64   `json:"min,omitempty"`
	Max     *float64   `json:"max,omitempty"`
	Average *float64   `json:"average,omitempty"`
	Count   int64      `json:"count"`
	At      *time.Time `json:"at,omitempty"`
}

// BuildInventory assembles the report from the live service state.
func BuildInventory(svc *app.Service, redact bool) Inventory {
	devices := svc.ListDevices()
	if redact {
		for i := range devices {
			devices[i].Properties = Redact(devices[i].Properties)
		}
	}
	sort.Slice(devices, func(i, j int) bool { return devices[i].ID < devices[j].ID })

	var sensors []SensorReport
	for _, st := range svc.Snapshot() {
		r := SensorReport{
			ID: st.Sensor.ID, Name: st.Sensor.Name, Unit: st.Sensor.Unit,
			Source: st.Sensor.Source, Status: string(st.Latest.Status), Reason: st.Latest.Reason,
			Count: st.Stats.Count,
		}
		if st.Latest.Value != nil {
			r.Value = st.Latest.Value
			t := st.Latest.Timestamp
			r.At = &t
		} else if r.Status == "" {
			r.Status = string(domain.StatusUnavailable)
		}
		if st.Stats.Count > 0 {
			mn, mx := st.Stats.Min, st.Stats.Max
			r.Min, r.Max = &mn, &mx
			if avg, ok := st.Stats.Mean(); ok {
				r.Average = &avg
			}
		}
		sensors = append(sensors, r)
	}
	return Inventory{
		SchemaVersion: 1,
		GeneratedAt:   time.Now().UTC(),
		Redacted:      redact,
		Devices:       devices,
		Sensors:       sensors,
	}
}

func WriteJSON(w io.Writer, inv Inventory) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(inv)
}

// WriteCSVWide writes one row per sensor. Numeric columns use invariant
// formatting; missing values stay empty, never zero.
func WriteCSVWide(w io.Writer, inv Inventory) error {
	cw := csv.NewWriter(w)
	defer cw.Flush()
	if err := cw.Write([]string{"sensor_id", "name", "unit", "source", "value", "min", "max", "average", "count", "status", "reason", "timestamp"}); err != nil {
		return err
	}
	for _, s := range inv.Sensors {
		rec := []string{
			s.ID, s.Name, s.Unit, s.Source,
			optFloat(s.Value), optFloat(s.Min), optFloat(s.Max), optFloat(s.Average),
			strconv.FormatInt(s.Count, 10), s.Status, s.Reason, optTime(s.At),
		}
		for i := range rec {
			rec[i] = escapeFormula(rec[i])
		}
		if err := cw.Write(rec); err != nil {
			return err
		}
	}
	return cw.Error()
}

func optFloat(v *float64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatFloat(*v, 'f', -1, 64)
}

func optTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// escapeFormula neutralizes CSV injection from untrusted device strings.
func escapeFormula(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	}
	return s
}

// WriteText renders a compact human-readable inventory.
// WriteHTML renders a single self-contained report page (no external assets),
// mirroring the CPU-Z/HWiNFO "save report" feature. All strings are escaped.
func WriteHTML(w io.Writer, inv Inventory) error {
	var b strings.Builder
	b.WriteString("<!doctype html><html lang=\"en\"><meta charset=\"utf-8\">")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width,initial-scale=1\">")
	fmt.Fprintf(&b, "<title>KitsuneHW report %s</title>", inv.GeneratedAt.Format("2006-01-02 15:04:05"))
	b.WriteString(`<style>
:root{color-scheme:light dark}
body{font:14px system-ui,'Segoe UI',sans-serif;margin:0;padding:24px;background:#f3f6fa;color:#14273a}
h1{font-size:20px;margin:0 0 4px}h2{font-size:15px;margin:28px 0 8px}
small{color:#4f6275}
table{border-collapse:collapse;width:100%;font-size:13px;background:#fff}
th,td{border:1px solid #cdd8e1;padding:5px 8px;text-align:left;vertical-align:top}
th{background:#e9eff5;font-weight:600}
td.num{text-align:right;font-variant-numeric:tabular-nums}
@media(prefers-color-scheme:dark){body{background:#0d1620;color:#edf3f7}small{color:#a8b9c9}
table{background:#14212e}th,td{border-color:#374959}th{background:#203140}}
</style><h1>KitsuneHW report</h1>`)
	fmt.Fprintf(&b, "<small>%s &middot; schema %d &middot; redacted=%t</small>", inv.GeneratedAt.Format(time.RFC3339), inv.SchemaVersion, inv.Redacted)
	b.WriteString("<h2>Devices</h2><table><tr><th>Category</th><th>Name</th><th>ID</th><th>Properties</th></tr>")
	for _, d := range inv.Devices {
		keys := make([]string, 0, len(d.Properties))
		for k := range d.Properties {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, html.EscapeString(k)+" = "+html.EscapeString(d.Properties[k]))
		}
		fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>",
			html.EscapeString(d.Category), html.EscapeString(d.DisplayName), html.EscapeString(d.ID), strings.Join(parts, "<br>"))
	}
	b.WriteString("</table><h2>Sensors</h2><table><tr><th>Sensor</th><th>ID</th><th>Status</th><th>Value</th><th>Min</th><th>Max</th><th>Avg</th><th>Samples</th><th>Source</th></tr>")
	for _, s := range inv.Sensors {
		val := "—"
		if s.Value != nil {
			val = html.EscapeString(optFloat(s.Value) + " " + s.Unit)
		}
		fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td><td>%s</td><td class=\"num\">%s</td><td class=\"num\">%s</td><td class=\"num\">%s</td><td class=\"num\">%s</td><td class=\"num\">%d</td><td>%s</td></tr>",
			html.EscapeString(s.Name), html.EscapeString(s.ID), html.EscapeString(s.Status), val,
			html.EscapeString(optFloat(s.Min)), html.EscapeString(optFloat(s.Max)), html.EscapeString(optFloat(s.Average)),
			s.Count, html.EscapeString(s.Source))
	}
	b.WriteString("</table></html>")
	_, err := io.WriteString(w, b.String())
	return err
}

func WriteText(w io.Writer, inv Inventory) error {
	var b strings.Builder
	fmt.Fprintf(&b, "KitsuneHW report %s (schema %d, redacted=%t)\n", inv.GeneratedAt.Format(time.RFC3339), inv.SchemaVersion, inv.Redacted)
	b.WriteString("\nDevices\n")
	for _, d := range inv.Devices {
		fmt.Fprintf(&b, "  [%s] %s (%s)\n", d.Category, d.DisplayName, d.ID)
	}
	b.WriteString("\nSensors\n")
	for _, s := range inv.Sensors {
		v := "—"
		if s.Value != nil {
			v = optFloat(s.Value) + " " + s.Unit
		}
		fmt.Fprintf(&b, "  %-40s %-14s %-10s %s\n", s.ID, v, s.Status, s.Name)
	}
	_, err := io.WriteString(w, b.String())
	return err
}
