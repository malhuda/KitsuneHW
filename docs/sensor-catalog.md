# Sensor catalog

Every metric is declared during discovery, then sampled. Sensor IDs are stable machine
keys and never localized.

| Sensor ID | Unit | Source | Notes |
|---|---|---|---|
| `win:cpu:0/load.total` | % | `NtQuerySystemInformation(SystemProcessorPerformanceInformation)` | Percentage of busy time across all logical processors |
| `win:cpu:0/load.coreN` | % | same | One reading per logical processor |
| `win:mem:0/used.percent` | % | `GlobalMemoryStatusEx` | `dwMemoryLoad`, physical memory in use |
| `win:mem:0/available.bytes` | B | `GlobalMemoryStatusEx` | `ullAvailPhys` |
| `win:disk:<letter>/free.percent` | % | `GetDiskFreeSpaceExW` | Free / total for that volume |
| `win:disk:<letter>/free.bytes` | B | `GetDiskFreeSpaceExW` | Free bytes available to the caller |
| `win:net:<key>/rx.bytes_per_sec` | B/s | `GetIfTable` | Delta of `dwInOctets` over monotonic elapsed time |
| `win:net:<key>/tx.bytes_per_sec` | B/s | `GetIfTable` | Delta of `dwOutOctets` |
| `win:system:0/uptime.seconds` | s | `GetTickCount64` | Seconds since boot, 64-bit |
| `win:storage:<index>/temp.composite` | C | `IOCTL_STORAGE_QUERY_PROPERTY` | Composite drive temperature; unsupported when drive omits descriptor |
| `win:gpu:<n>/utilization.total` | % | `PDH` `\GPU Engine(*)\Utilization Percentage` | Busiest engine percentage; engines run in parallel so the total is a max, not a sum |
| `win:gpu:<n>/utilization.<engine>` | % | same | One per engine type (`3d`, `compute`, `copy`, `video-decode`, ...); processes sharing an engine sum, capped at 100 |
| `win:gpu:<n>/vram.used.bytes` | B | `PDH` `\GPU Adapter Memory(*)\Dedicated Usage` | Dedicated (local) VRAM in use, `phys_0` segment only |
| `win:gpu:<n>/vram.used.percent` | % | same | Used / adapter VRAM size from the display registry (`HardwareInformation.qwMemorySize`) |
| `win:power:0/charge.percent` | % | `GetSystemPowerStatus` | Battery percent; unavailable when API reports unknown |
| `win:power:0/ac.online` | state | `GetSystemPowerStatus` | `1` on AC, `0` on battery |
| `lhm:<hw>/temp.<n>` | C | LibreHardwareMonitor WMI `Sensor` | Opt-in mirror, see below |
| `lhm:<hw>/fan.<n>` | RPM | same | Fan channels |
| `lhm:<hw>/voltage.<n>` | V | same | Voltage rails |
| `lhm:<hw>/power.<n>` | W | same | Power draw |

### LibreHardwareMonitor mirror (opt-in)

Set `KITSUNE_LHM=1` and run LibreHardwareMonitor with its WMI provider enabled. KitsuneHW
then mirrors that program's sensors: it never installs, starts or configures it. Only
Temperature, Fan, Voltage and Power are mapped; Load, Clock and Control stay with the native
collector. Device IDs derive from the hardware path (`/amdcpu/0` becomes `lhm:amdcpu:0`) and
sensor IDs append the type and per-hardware index, e.g. `lhm:amdcpu:0/temp.2`.

WMI output exists only in LibreHardwareMonitor 0.9.4 and older; 0.9.5 removed it with .NET 10.
A missing namespace is reported as an `unavailable` capability, not an error. Sensors are
declared when KitsuneHW starts, so launch LibreHardwareMonitor first. Queries run at most
every 2 s and are cached in between. After one timeout the provider stops polling because a
hung COM call cannot be cancelled. LibreHardwareMonitor publishes `0` for a sensor with no
current value (`Value = sensor.Value ?? 0`). A zero temperature is treated as missing data
(`unavailable`); a zero fan, voltage or power is kept because those can genuinely be zero.

## Semantics

- CPU load uses the delta of kernel+user time against idle time between two polls. The first
  poll has no baseline and reports `unavailable` with reason `baseline pending`.
- Network counters in `MIB_IFROW` are 32-bit and wrap every ~4 GiB. `domain.Counter32`
  handles one wrap per interval and drops larger jumps.
- A drive that is present but not ready (empty card reader) yields `unavailable`, not `0`.
- `min`/`max`/`average` are session statistics over valid samples only. Average is the
  arithmetic sample mean and resets on demand; it is not time-weighted.

## Not collected

Temperature, voltage, fan RPM, power, clocks, SMART: no documented unprivileged API is used, so
those sensors are absent rather than fabricated, except where the opt-in LibreHardwareMonitor
mirror supplies them. GPU utilization and dedicated VRAM are collected from PDH; GPU
temperature, clocks, fan and power are absent because PDH has no such counters. Filters and
pseudo-adapters that share a parent MAC are collapsed in inventory to avoid duplicate counters.

### GPU identity

PDH GPU instances are keyed by adapter LUID, which changes every boot and cannot be a sensor
identity. DXGI (`CreateDXGIFactory1` + `IDXGIAdapter1::GetDesc1`) maps each LUID to its PCI
vendor/device, joined to the display-driver registry inventory. Sensors hang off the stable
`win:gpu:<n>` IDs. If two adapters share VEN/DEV and SUBSYS/REV cannot separate them, the pair
is dropped rather than guessed.
