# Feature coverage vs HWiNFO / CPU-Z / GPU-Z

This page answers one question: for each well-known feature of those tools, can
KitsuneHW read it on Windows without a kernel driver, administrator rights, or a
vendor SDK? Every row is based on the API listed, not on marketing parity.

Statuses: `done` (implemented and readable on a normal desktop), `partial`
(implemented, depends on hardware/driver), `blocked` (needs a signed kernel
driver or vendor SDK, out of scope for a user-mode, driverless tool).

| Feature | Where | Status | How / why |
|---|---|---|---|
| CPU model, vendor, family/stepping | Hardware | done | `HARDWARE\DESCRIPTION\System\CentralProcessor\0` registry |
| CPU cores / logical processors | Hardware | done | `GetActiveProcessorCount`, `runtime.NumCPU` |
| Per-core load, total load | Overview, Sensors | done | `NtQuerySystemInformation(SystemProcessorPerformanceInformation)` |
| Per-core current clock / max clock | Sensors | done | `CallNtPowerInformation(ProcessorInformation)` |
| CPU rated base clock | Hardware | done | `~MHz` registry value |
| L1/L2/L3 cache sizes | Hardware | done | SMBIOS type 7 |
| Socket / package | Hardware | done | SMBIOS type 4 (`ProcessorInformation`) |
| Instruction sets (SSE4.2, AVX2...) | — | blocked | `IsProcessorFeaturePresent` covers a few flags only; CPUID leaf 7 would need a per-arch assembly stub. Not attempted. |
| Memory total / available / used | Overview | done | `GlobalMemoryStatusEx` |
| DIMM count, size, speed, part number, type | Hardware | done | SMBIOS type 17 |
| Memory timings (tCL/tRCD/tRP) | — | blocked | Not in SMBIOS type 17; requires SPD over SMBus (kernel driver) |
| EXPO/XMP profiles | — | blocked | SPD EEPROM over SMBus |
| Motherboard, chipset, BIOS version/date | Hardware | done | SMBIOS + BIOS registry keys |
| GPU model, vendor, driver version/date, VRAM | Hardware | done | Display driver registry, `EnumDisplayDevices` |
| GPU utilization / VRAM used | Sensors | done | `PDH` `\GPU Engine(*)\Utilization Percentage` (per-engine, adapter total = busiest engine) and `\GPU Adapter Memory(*)\Dedicated Usage`; LUID resolved to the device through DXGI. Unprivileged, no driver |
| GPU temperature / fan / power / clocks | — | blocked | PDH exposes no such GPU counter. Requires a vendor SDK or driver; mirrored from a running LibreHardwareMonitor ≤0.9.4 over WMI when `KITSUNE_LHM=1`. |
| Storage physical drives, bus, size, serial | Hardware | done | `IOCTL_STORAGE_QUERY_PROPERTY`, `IOCTL_DISK_GET_LENGTH_INFO` |
| Volume label, filesystem, free space | Overview | done | `GetDiskFreeSpaceEx`, `GetVolumeInformation` |
| Disk read/write throughput | Sensors | done | `IOCTL_DISK_PERFORMANCE` |
| Drive temperature | Sensors | partial | `STORAGE_TEMPERATURE_DATA_DESCRIPTOR`; many SATA drives omit it |
| Drive failure prediction | Sensors | partial | `IOCTL_STORAGE_PREDICT_FAILURE`; USB bridges usually refuse |
| SMART attributes (reallocated sectors, wear) | Sensors | partial | `IOCTL_SMART_READ_DATA`; needs administrator rights, absent from most consumer NVMe paths |
| Fan speed | — | partial | Blocked for the native collector (SuperI/O / EC not exposed to user mode). Mirrored from a running LibreHardwareMonitor ≤0.9.4 over WMI when `KITSUNE_LHM=1`. |
| Voltages (VCore, +12V, +3.3V) | — | partial | Same EC/SuperI/O barrier; mirrored via the opt-in LibreHardwareMonitor WMI provider. |
| CPU package power / temperature | — | partial | Native read needs `MSR 0x611`/`0x1A2` (kernel driver). Mirrored from a running LibreHardwareMonitor ≤0.9.4 over WMI when `KITSUNE_LHM=1`. |
| Thermal throttling flags | — | blocked | MSR access |
| Battery charge, AC state, runtime | Sensors | done | `GetSystemPowerStatus` |
| Battery wear / cycle count | — | blocked | Needs `BatteryClass` IOCTLs + firmware data; many OEMs omit it |
| Network adapter inventory + RX/TX rate | Sensors | done | `GetIfTable` |
| NIC link speed / error counters | Hardware | done | `MIB_IFROW` fields |
| Real-time graphs | Overview | done | In-memory ring buffer, drawn as SVG |
| Log to file | Toolbar "Start logging" | done | CSV, 1 row per sensor per tick |
| Reports (text / CSV / JSON / HTML) | Toolbar export | done | `internal/report` |
| Customizable alerts | Settings → Dashboard | done | Five local thresholds persist across launches. Alerts evaluate valid readings in the desktop UI, not as a background service. |
| CPU benchmark | CLI `bench --duration 2s` | done | Measures single-worker SHA-256 throughput in MiB/s. Compare only the same workload version. |
| Stress / system stability test | — | not implemented | The bounded benchmark is not a thermal or stability diagnostic. |
| Remote monitoring (network) | — | blocked | Deliberately absent: opens a listening socket; a read-only HTTP API is a separate, opt-in project |
| Persisted history across restarts | — | planned | Ring buffer is in-memory only today |

## The hard line

`blocked` rows are not laziness. On Windows, fan tachometers, voltage rails,
CPU package temperature and MSRs live behind a signed kernel driver or a
vendor SDK. HWiNFO, CPU-Z and GPU-Z each ship that driver. KitsuneHW is
driverless and unprivileged by design, so those readings stay honestly
unavailable instead of being guessed.

If you want them anyway, the decision is: (a) add an optional signed kernel
driver, or (b) bundle a per-vendor SDK (AMD/Intel/NVIDIA). Both change the
security profile of the app and need a separate review.
