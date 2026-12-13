# KitsuneHW

[![CI](https://github.com/malhuda/KitsuneHW/actions/workflows/ci.yml/badge.svg)](https://github.com/malhuda/KitsuneHW/actions/workflows/ci.yml)
[![Installers](https://github.com/malhuda/KitsuneHW/actions/workflows/packaging.yml/badge.svg)](https://github.com/malhuda/KitsuneHW/actions/workflows/packaging.yml)

**KitsuneHW** is an offline hardware inventory and sensor monitor for Windows, Linux, and macOS. It does not install drivers or send telemetry. Missing readings stay missing.

## Download

Pick the asset for your OS and CPU on the [Releases page](https://github.com/malhuda/KitsuneHW/releases/latest). Every `v*` tag publishes installers and packages there. Untagged builds stay in [Actions → Packaging](https://github.com/malhuda/KitsuneHW/actions/workflows/packaging.yml) as workflow artifacts.

| Platform | CPU | Asset | Install |
| --- | --- | --- | --- |
| Windows | x64, ARM64 | `kitsunehw-amd64-installer.exe`, `kitsunehw-arm64-installer.exe` | Run the installer. WebView2 is required. |
| Linux | x64, ARM64 | `kitsunehw_amd64.*`, `kitsunehw_arm64.*` (`.deb`, `.rpm`, `.pkg.tar.zst`) | Install with `apt`, `dnf`, or `pacman`. Desktop requires GTK4 and WebKitGTK 6.0. |
| macOS | Intel + Apple Silicon | `kitsunehw-universal.dmg` | Open the disk image and drag KitsuneHW to Applications. |

Release packages are not signed or notarized. macOS may need **Open Anyway** in System Settings, and Windows SmartScreen may warn. See [packaging instructions](docs/packaging.md) for architectures, prerequisites, and local builds.

## Features

- Desktop dashboard with live charts, hardware details, searchable sensors, and threshold alerts.
- Sensor readings include current, minimum, maximum, average, and status. Diagnostics distinguish unavailable, unsupported, and denied readings.
- CSV session logs and CSV, JSON, HTML, and text reports. Reports redact identifying hardware and network fields by default.
- Headless CLI, English/Indonesian/Japanese UI, and light/dark/system themes.

## Sensor coverage

| Platform | Native collection | Limits |
| --- | --- | --- |
| Windows | CPU load and clocks, memory, storage, network, GPU utilization and VRAM, battery, system inventory | GPU temperature, fans, voltage, and power are not exposed by the default APIs. Some disk sensors depend on the drive and driver. |
| Linux | CPU load, memory, storage, network, uptime, and readable thermal/hwmon sensors | Sensors depend on kernel drivers and permissions. Tested with fixtures and WSL; physical hwmon coverage varies. |
| macOS | Basic CPU and memory inventory, uptime, and readings where exposed by the OS. CPU load needs `kern.cp_time`, which recent Apple Silicon kernels report as zero; it then shows as unsupported. | Sensor coverage is limited. Cross-compilation does not verify readings on Mac hardware. |

Windows can optionally mirror an already-running compatible LibreHardwareMonitor using `KITSUNE_LHM=1`. This is off by default. See [hardware testing](docs/testing-hardware.md) for recorded evidence. GitHub-hosted tests run on runner hardware or VMs, not on a representative set of physical GPUs or motherboards.

## Build and run

Use the Go version in [`go.mod`](go.mod). The desktop also needs Node.js 22, Wails v3, and platform libraries listed in [packaging](docs/packaging.md).

```sh
go run ./cmd/kitsunehw-cli inventory --format text
go run ./cmd/kitsunehw-cli sensors --once --format json
go run ./cmd/kitsunehw-cli doctor
go test ./internal/... ./cmd/...
```

On Windows x64, run `pwsh -File scripts/build-desktop.ps1`, then open `bin/KitsuneHW.exe`. Use CLI `--demo` or desktop `KITSUNE_DEMO=1` for clearly labeled synthetic data.

## Credits and license

Created by **M. Alhuda, S.Kom · Indonesia**. HWiNFO, CPU-Z, and GPU-Z are references, not affiliates.

See [LICENSE](LICENSE) and [artwork sources](docs/vendor-artwork.md). Third-party marks are not covered by the application license.
