package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"kitsunehw/internal/app"
	"kitsunehw/internal/domain"
	"kitsunehw/internal/report"
)

// DesktopService is the only Go surface exposed to JavaScript. It exposes no
// generic command execution, no arbitrary file reads and no hardware writes.
type DesktopService struct {
	svc  *app.Service
	demo bool

	logMu   sync.Mutex
	logFile *os.File
	logPath string
	logRows int
}

func (d *DesktopService) IsDemo() bool { return d.demo }

func (d *DesktopService) ListDevices() []domain.Device { return d.svc.ListDevices() }

func (d *DesktopService) GetDevice(id string) (domain.Device, bool) { return d.svc.GetDevice(id) }

func (d *DesktopService) ListSensors() []domain.Sensor { return d.svc.ListSensors() }

func (d *DesktopService) Snapshot() []app.SensorState { return d.svc.Snapshot() }

func (d *DesktopService) QuerySeries(sensorID string) []app.Point { return d.svc.QuerySeries(sensorID) }

func (d *DesktopService) ResetStatistics(sensorID string) { d.svc.ResetStatistics(sensorID) }

func (d *DesktopService) ProviderHealth() []app.ProviderHealth { return d.svc.ProviderHealth() }

func (d *DesktopService) DiscoveryErrors() []string { return d.svc.DiscoveryErrors() }

func (d *DesktopService) Capabilities() []domain.Capability {
	return d.svc.Capabilities(context.Background())
}

// Summary is the Overview payload: stable device rows plus key live metrics.
type Summary struct {
	Devices     []domain.Device `json:"devices"`
	SensorCount int             `json:"sensorCount"`
	Uptime      *float64        `json:"uptimeSeconds"`
	CPUModel    string          `json:"cpuModel"`
	MemUsedPct  *float64        `json:"memUsedPercent"`
	StartedAt   string          `json:"startedAt"`
}

func (d *DesktopService) GetSummary() Summary {
	s := Summary{Devices: d.svc.ListDevices(), StartedAt: d.svc.StartedAt().Format("2006-01-02T15:04:05Z")}
	sort.Slice(s.Devices, func(i, j int) bool { return s.Devices[i].Category < s.Devices[j].Category })
	s.SensorCount = len(d.svc.ListSensors())
	for _, st := range d.svc.Snapshot() {
		if st.Latest.Value == nil {
			continue
		}
		switch st.Sensor.ID {
		case "win:system:0/uptime.seconds":
			v := *st.Latest.Value
			s.Uptime = &v
		case "win:mem:0/used.percent":
			v := *st.Latest.Value
			s.MemUsedPct = &v
		}
	}
	for _, dev := range s.Devices {
		if dev.Category == "cpu" {
			s.CPUModel = dev.DisplayName
		}
	}
	return s
}

// ExportReport writes a report next to the user config dir and returns the path.
// Format is "json", "csv" or "text".
func (d *DesktopService) ExportReport(format string) (string, error) {
	switch format {
	case "json", "csv", "html", "text":
	default:
		return "", fmt.Errorf("unsupported report format")
	}
	path := reportPath("kitsunehw-report." + format)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	inv := report.BuildInventory(d.svc, true) // always redacted by default
	switch format {
	case "json":
		err = report.WriteJSON(f, inv)
	case "csv":
		err = report.WriteCSVWide(f, inv)
	case "text":
		err = report.WriteText(f, inv)
	case "html":
		err = report.WriteHTML(f, inv)
	default:
		return "", fmt.Errorf("unsupported format %q", format)
	}
	if err != nil {
		return "", err
	}
	return path, nil
}

// StartLogging appends sensor samples to a CSV file until StopLogging is called.
// Returns the output path. This is the desktop equivalent of the CLI `log`
// command and of HWiNFO's "log to file" feature.
func (d *DesktopService) StartLogging() (string, error) {
	d.logMu.Lock()
	defer d.logMu.Unlock()
	if d.logFile != nil {
		return d.logPath, fmt.Errorf("logging already running")
	}
	path := reportPath("kitsunehw-log-" + time.Now().UTC().Format("20060102-150405") + ".csv")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	if _, err := fmt.Fprintln(f, "timestamp_utc,sensor_id,name,value,unit,status"); err != nil {
		f.Close()
		return "", err
	}
	d.logFile, d.logPath, d.logRows = f, path, 0
	return path, nil
}

// StopLogging closes the current log file and reports how many samples were
// written. Safe to call when logging is not running.
func (d *DesktopService) StopLogging() (string, int, error) {
	d.logMu.Lock()
	defer d.logMu.Unlock()
	if d.logFile == nil {
		return "", 0, nil
	}
	err := d.logFile.Close()
	path, rows := d.logPath, d.logRows
	d.logFile, d.logPath, d.logRows = nil, "", 0
	return path, rows, err
}

// AppendLogSnapshot writes the current readings to the active log file. The
// frontend calls this on its poll tick so the log follows the display cadence.
func (d *DesktopService) AppendLogSnapshot() (int, error) {
	d.logMu.Lock()
	defer d.logMu.Unlock()
	if d.logFile == nil {
		return 0, nil
	}
	written := 0
	for _, st := range d.svc.Snapshot() {
		val := ""
		if st.Latest.Value != nil {
			val = fmt.Sprintf("%g", *st.Latest.Value)
		}
		ts := ""
		if !st.Latest.Timestamp.IsZero() {
			ts = st.Latest.Timestamp.UTC().Format(time.RFC3339Nano)
		}
		if _, err := fmt.Fprintf(d.logFile, "%s,%s,%s,%s,%s,%s\n",
			ts, csvQuote(st.Sensor.ID), csvQuote(st.Sensor.Name), val,
			csvQuote(st.Sensor.Unit), st.Latest.Status); err != nil {
			return written, err
		}
		written++
	}
	d.logRows += written
	return written, nil
}

// csvQuote prevents a sensor name with a comma or quote from corrupting a row.
func csvQuote(s string) string {
	if !strings.ContainsAny(s, ",\"\r\n") {
		return s
	}
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}
