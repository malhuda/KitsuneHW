# Development

## Toolchain

- Go 1.26+ (validated on 1.27.4 windows/amd64)
- Node 22+, npm 11
- Wails v3 CLI pinned: `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0`
- Windows: WebView2 runtime (present on Windows 10/11 by default)

Do not mix Wails v2 APIs into this project; everything targets v3.

## Checks

```bash
go fmt ./...
go vet ./...
go test ./...
cd frontend && npm run typecheck && npm run build
```

`go test -race` requires cgo (`CGO_ENABLED=1` and a C toolchain); it is off by default here.

## Desktop workflow

```bash
powershell -File scripts/build-desktop.ps1 # Windows amd64 release, embedded icon, GUI subsystem
powershell -File scripts/test-desktop.ps1  # packaged WebView smoke test using an isolated demo profile
node --test frontend/tests/theme.test.mjs # verify text contrast for both palettes
wails3 generate bindings          # after changing the Go service surface
wails3 dev -config ./build/config.yml   # hot reload
```

Bindings live in `frontend/bindings` and are generated; never edit them by hand. The Vite
plugin maps `./bindings` to that directory.

## Optional LibreHardwareMonitor mirror

`KITSUNE_LHM=1` registers the `lhm` provider in both the desktop app and the CLI. It reads
the `root\LibreHardwareMonitor` WMI namespace that a running LibreHardwareMonitor 0.9.4 or
older publishes, mapping only Temperature, Fan, Voltage and Power sensors. Nothing is
installed, started or written, and the provider is off by default so a normal run makes no
COM calls.

```bash
# PowerShell: mirror a running LibreHardwareMonitor
$env:KITSUNE_LHM = "1"
./bin/kitsunehw-cli.exe sensors --once --format text
```

The namespace is absent when LibreHardwareMonitor is not running or is 0.9.5+, which removed
WMI output with .NET 10. KitsuneHW reports that as an `unavailable` capability. Sensors are
declared during the startup discovery pass, so start LibreHardwareMonitor before KitsuneHW
(or restart KitsuneHW after it). Queries are throttled to one every 2 s and cached in
between; a timed-out query stops further polling because the COM call cannot be cancelled.
The provider lives in `internal/collector/lhm` and does not modify the native `windows`
collector.

## Adding a sensor

1. Add the device/sensor in the provider's discovery step with a stable ID.
2. Emit a `domain.Reading` in `Sample` with unit, source, status and timestamp. Use `nil`
   for unavailable; never a placeholder number.
3. If it is a counter, wrap it in `domain.CounterState`/`Counter32`.
4. Add the metric to `docs/sensor-catalog.md` and the evidence state to
   `docs/support-matrix.md`.
5. Add a unit test for any conversion or edge case (reset, wrap, first sample, permission
   denied).

## Fixtures

`testdata/` holds generated reports for inspection. Anything based on real hardware must be
redacted; do not commit raw SMBIOS dumps or serial numbers.
