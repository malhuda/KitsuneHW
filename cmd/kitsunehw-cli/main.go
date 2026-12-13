// Command kitsunehw-cli is the headless entry point. It never imports Wails or
// any GUI dependency, so it builds and runs on servers without a desktop.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"kitsunehw/internal/app"
	"kitsunehw/internal/collector/mock"
	"kitsunehw/internal/registry"
	"kitsunehw/internal/report"
)

const usage = `kitsunehw-cli — headless hardware inventory and monitoring

Usage:
  kitsunehw-cli inventory [--format json|text] [--redact=false]
  kitsunehw-cli sensors   [--once | --watch] [--interval 1s] [--format json|text]
  kitsunehw-cli report    [--format json|csv|html|text] [--output FILE] [--redact=false]
  kitsunehw-cli log       [--interval 2s] [--output FILE] [--duration 0]
  kitsunehw-cli doctor    [--format json]
  kitsunehw-cli bench     [--duration 2s]

Global:
  --demo    use the deterministic fake provider (clearly labeled DEMO)
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	cmd := os.Args[1]
	args := os.Args[2:]

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error
	switch cmd {
	case "inventory":
		err = cmdInventory(ctx, args)
	case "sensors":
		err = cmdSensors(ctx, args)
	case "report":
		err = cmdReport(ctx, args)
	case "log":
		err = cmdLog(ctx, args)
	case "bench":
		err = cmdBench(ctx, args, os.Stdout)
	case "doctor":
		err = cmdDoctor(ctx, args)
	case "-h", "--help", "help":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", cmd, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func newService(interval time.Duration, demo bool) (*app.Service, context.CancelFunc, error) {
	reg := registry.New()
	if demo {
		reg.Add(mock.New())
	} else {
		platformProviders(reg)
	}
	svc := app.New(reg, interval)
	stop, err := svc.Start(context.Background())
	if err != nil {
		return nil, nil, err
	}
	return svc, stop, nil
}

func addDemoFlag(fs *flag.FlagSet) *bool {
	return fs.Bool("demo", false, "use the deterministic fake provider (DEMO data)")
}

func cmdInventory(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("inventory", flag.ExitOnError)
	format := fs.String("format", "json", "json or text")
	redact := fs.Bool("redact", true, "redact serial numbers, MAC/IP and hostnames")
	demo := addDemoFlag(fs)
	fs.Parse(args)

	svc, stop, err := newService(time.Second, *demo)
	if err != nil {
		return err
	}
	defer stop()
	// Live values need a baseline from rate-based collectors; without it the
	// report would show every reading as unavailable.
	svc.WaitBaseline(ctx, 1200*time.Millisecond)
	inv := report.BuildInventory(svc, *redact)
	if *demo {
		fmt.Fprintln(os.Stderr, "DEMO mode: readings are synthetic")
	}
	switch *format {
	case "json":
		return report.WriteJSON(os.Stdout, inv)
	case "text":
		return report.WriteText(os.Stdout, inv)
	}
	return fmt.Errorf("unsupported format %q", *format)
}

func cmdSensors(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("sensors", flag.ExitOnError)
	once := fs.Bool("once", false, "sample once and exit")
	watch := fs.Bool("watch", false, "stream samples until interrupted")
	interval := fs.Duration("interval", time.Second, "poll interval")
	format := fs.String("format", "json", "json or text")
	demo := addDemoFlag(fs)
	fs.Parse(args)

	if !*watch {
		*once = true
	}
	svc, stop, err := newService(*interval, *demo)
	if err != nil {
		return err
	}
	defer stop()
	if *demo {
		fmt.Fprintln(os.Stderr, "DEMO mode: readings are synthetic")
	}

	// The first poll from rate-based collectors has no baseline. Wait for two
	// intervals so `--once` returns real values where the OS supports them.
	wait := *interval
	if *once && wait < 2*time.Second {
		wait = 2 * time.Second
	}
	svc.WaitBaseline(ctx, wait)

	if *once {
		return printSnapshot(svc, *format)
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(*interval):
			if err := printSnapshot(svc, *format); err != nil {
				return err
			}
		}
	}
}

func printSnapshot(svc *app.Service, format string) error {
	if format == "text" {
		inv := report.BuildInventory(svc, true)
		return report.WriteText(os.Stdout, inv)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(svc.Snapshot())
}

func cmdReport(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("report", flag.ExitOnError)
	format := fs.String("format", "json", "json, csv or text")
	output := fs.String("output", "", "output file (default stdout)")
	redact := fs.Bool("redact", true, "redact serial numbers, MAC/IP and hostnames")
	demo := addDemoFlag(fs)
	fs.Parse(args)

	svc, stop, err := newService(time.Second, *demo)
	if err != nil {
		return err
	}
	defer stop()
	svc.WaitBaseline(ctx, 2*time.Second)
	inv := report.BuildInventory(svc, *redact)

	w := os.Stdout
	if *output != "" {
		// Write to a temp file then rename: a partial export must never replace
		// a previous good report.
		tmp := *output + ".tmp"
		if dir := filepath.Dir(tmp); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
		}
		f, err := os.Create(tmp)
		if err != nil {
			return err
		}
		w = f
		defer func() {
			f.Close()
			if err := os.Rename(tmp, *output); err != nil {
				fmt.Fprintln(os.Stderr, "rename failed:", err)
				os.Remove(tmp)
			}
		}()
	}

	switch *format {
	case "json":
		return report.WriteJSON(w, inv)
	case "csv":
		return report.WriteCSVWide(w, inv)
	case "html":
		return report.WriteHTML(w, inv)
	case "text":
		return report.WriteText(w, inv)
	}
	return fmt.Errorf("unsupported format %q", *format)
}

func cmdLog(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("log", flag.ExitOnError)
	interval := fs.Duration("interval", 2*time.Second, "sample interval")
	output := fs.String("output", "sensors.csv", "CSV output path")
	duration := fs.Duration("duration", 0, "stop after this duration (0 = until interrupted)")
	demo := addDemoFlag(fs)
	fs.Parse(args)

	svc, stop, err := newService(*interval, *demo)
	if err != nil {
		return err
	}
	defer stop()
	svc.WaitBaseline(ctx, *interval)

	f, err := os.Create(*output)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := fmt.Fprintln(f, "timestamp_utc,sensor_id,name,value,unit,status"); err != nil {
		return err
	}

	limitCtx := ctx
	if *duration > 0 {
		var cancel context.CancelFunc
		limitCtx, cancel = context.WithTimeout(ctx, *duration)
		defer cancel()
	}
	ticker := time.NewTicker(*interval)
	defer ticker.Stop()
	for {
		select {
		case <-limitCtx.Done():
			return nil
		case <-ticker.C:
			for _, st := range svc.Snapshot() {
				val := ""
				if st.Latest.Value != nil {
					val = fmt.Sprintf("%g", *st.Latest.Value)
				}
				ts := ""
				if !st.Latest.Timestamp.IsZero() {
					ts = st.Latest.Timestamp.UTC().Format(time.RFC3339Nano)
				}
				fmt.Fprintf(f, "%s,%s,%s,%s,%s,%s\n",
					ts, csvEscape(st.Sensor.ID), csvEscape(st.Sensor.Name), val,
					st.Sensor.Unit, st.Latest.Status)
			}
		}
	}
}

func csvEscape(s string) string {
	needs := false
	for _, r := range s {
		if r == ',' || r == '"' || r == '\n' || r == '\r' {
			needs = true
			break
		}
	}
	if !needs {
		return s
	}
	return `"` + replaceAll(s, `"`, `""`) + `"`
}

func replaceAll(s, old, new string) string {
	out := ""
	for {
		i := indexOf(s, old)
		if i < 0 {
			return out + s
		}
		out += s[:i] + new
		s = s[i+len(old):]
	}
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

type doctorReport struct {
	Time      time.Time            `json:"time"`
	OS        string               `json:"os"`
	Arch      string               `json:"arch"`
	Platform  string               `json:"platform"`
	DataDir   string               `json:"dataDir"`
	Providers []app.ProviderHealth `json:"providers"`
	Caps      []capabilityRow      `json:"capabilities"`
	Discovery []string             `json:"discoveryErrors,omitempty"`
	Counts    map[string]int       `json:"counts"`
}

type capabilityRow struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

func cmdDoctor(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ExitOnError)
	format := fs.String("format", "json", "json only for now")
	demo := addDemoFlag(fs)
	fs.Parse(args)
	_ = format

	svc, stop, err := newService(time.Second, *demo)
	if err != nil {
		return err
	}
	defer stop()
	svc.WaitBaseline(ctx, 1500*time.Millisecond)

	dir, _ := os.UserConfigDir()
	rep := doctorReport{
		Time:      time.Now().UTC(),
		OS:        osName(),
		Arch:      arch(),
		Platform:  platformNote(),
		DataDir:   filepath.Join(dir, "KitsuneHW"),
		Providers: svc.ProviderHealth(),
		Discovery: svc.DiscoveryErrors(),
		Counts: map[string]int{
			"devices": len(svc.ListDevices()),
			"sensors": len(svc.ListSensors()),
		},
	}
	for _, c := range svc.Capabilities(ctx) {
		rep.Caps = append(rep.Caps, capabilityRow{ID: c.ID, Status: string(c.Status), Reason: c.Reason})
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(rep)
}
