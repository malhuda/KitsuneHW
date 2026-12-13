# TASKS

## Done (M0 + M1 core)
- [x] Repo scaffold, pinned Wails v3.0.0 / React / Tailwind v4
- [x] Domain contracts, counter helpers, provider interface
- [x] Registry, scheduler with backoff, mock provider
- [x] Windows: CPU load, memory, volumes, NIC throughput, board/BIOS, uptime
- [x] Headless CLI (inventory, sensors, report, log, doctor)
- [x] Desktop UI: Overview, Hardware, Sensors, Diagnostics, theme, i18n
- [x] CSV/JSON/text exports with default redaction
- [x] Unit tests and CI workflow

## Next (smallest-first)
1. Persist history to SQLite (`modernc.org/sqlite`), WAL, bounded retention
2. Storage health via `IOCTL_STORAGE_QUERY_PROPERTY` + NVMe SMART log
3. DIMM inventory (SMBIOS type 17) via `GetSystemFirmwareTable`
4. Battery / AC status via `GetSystemPowerStatus`
5. GPU inventory + utilization/VRAM via DXGI adapter identity and PDH counters
6. Alert rules over live sensors
7. Charts with uPlot over in-memory history
8. Linux collectors (procfs, sysfs, hwmon)
