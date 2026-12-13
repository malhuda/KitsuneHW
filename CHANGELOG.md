# Changelog

All notable changes. SemVer once releases exist.

## Unreleased

- Reworked the desktop shell: responsive rail, working export format selector (CSV/JSON/HTML/text), CSV session logging from the toolbar, and a localized alert strip for live thresholds.
- Added an HTML report writer with escaped device strings.
- Replaced mixed light/dark surfaces with contrast-tested theme tokens. Settings now uses TypeUI controls for persisted English, Indonesian, Japanese and light/dark/system preferences.
- Added bundled vendor artwork for identified processors, with a generic fallback. See `docs/vendor-artwork.md`.
- Replaced dashboard bars with CPU and RAM time-series line charts that preserve missing samples as gaps.
- Added read-only Windows physical storage and GPU inventory, optional drive temperature and failure prediction probes, and battery charge and AC readings.
- Added Windows GPU utilization and dedicated VRAM sensors from documented PDH counters (`\GPU Engine(*)\Utilization Percentage`, `\GPU Adapter Memory(*)\Dedicated Usage`). Per-engine percentages plus a busiest-engine adapter total; LUIDs are resolved to the registry inventory through DXGI so sensor IDs stay stable across boots. Temperature, clocks, fan and power remain unsupported: PDH has no such GPU counters.
- Documented which HWiNFO/CPU-Z/GPU-Z features are reachable without a kernel driver in `docs/feature-coverage.md`.
- Added an opt-in `lhm` provider (`KITSUNE_LHM=1`) that mirrors Temperature, Fan, Voltage and Power sensors from a running LibreHardwareMonitor 0.9.4 or older over WMI. Off by default; a missing namespace reports an `unavailable` capability.

## [0.1.0] - 2026-12-12

### Added
- Domain contracts: `Device`, `Sensor`, `Reading` with status, unit, source, UTC timestamp,
  sequence and optional reason; `nil` value means unavailable.
- Counter-to-rate helpers that drop resets and 32-bit wraps.
- Provider registry with concurrent, timeout-bounded discovery and partial results.
- Scheduler with one worker per provider, per-poll timeout, exponential backoff and no
  overlapping polls.
- Windows provider (no admin, no WMI, no PowerShell): CPU identity and per-core/total load,
  memory, volumes and free space, NIC inventory and throughput, board/BIOS identity, uptime;
  physical storage inventory/reliability probes, GPU inventory, and battery/AC state where
  runtime APIs expose them.
- In-memory live state with 15-minute ring per sensor and session min/max/mean statistics.
- Reports: JSON (versioned schema), wide CSV with formula-injection escaping, plain text;
  serial/MAC/IP/hostname redaction on by default.
- Headless CLI: `inventory`, `sensors`, `report`, `log`, `doctor`, plus `--demo`.
- Desktop UI (Wails v3, React, Tailwind v4): Overview, Hardware tree + detail, Sensors table
  (sort, filter, per-sensor reset), Diagnostics (provider health, capabilities), light/dark/
  system theme, English/Indonesian.
- Tests for counters, statistics, redaction, CSV escaping, scheduler behavior and service
  state.

### Known limits
- No temperature, fan, voltage, power, SMART, GPU or battery sensors yet; they report
  `unavailable` rather than guessed data.
- No persisted history, alerts or HTTP API yet.
- Linux provider is a placeholder that declares itself unavailable.
- `go test -race` requires cgo, disabled by default on this machine.
