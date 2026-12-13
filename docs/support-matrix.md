# Support matrix

Statuses: `implemented` (code exists), `fixture-tested` (tests only, no real hardware),
`hardware-verified` (confirmed on physical hardware), `unsupported` (explicitly not offered),
`planned`.

| Capability | Windows | Evidence state | Linux |
|---|---|---|---|
| CPU model and topology | implemented | hardware-verified (AMD Ryzen 5 PRO 4650U, Win10 LTSC) | planned |
| CPU per-core / total load | implemented | hardware-verified | planned |
| Memory total / available / used | implemented | hardware-verified | planned |
| Logical volume inventory + free space | implemented | hardware-verified (C:) | planned |
| NIC inventory + RX/TX throughput | implemented | hardware-verified (Wi-Fi + Ethernet virtual adapters) | planned |
| Motherboard / BIOS identity | implemented | hardware-verified (LENOVO 20UGS3NX00) | planned |
| Uptime | implemented | hardware-verified | planned |
| Physical DIMM inventory (size, speed, type, part number) | implemented | runtime-dependent (`GetSystemFirmwareTable('RSMB')` SMBIOS type 17); unavailable when firmware table access is blocked | planned |
| CPU current / max clock | implemented | hardware-verified (`CallNtPowerInformation(ProcessorInformation)`); per-core MHz | planned |
| CPU temperature / power / voltage | partial | opt-in mirror of a running LibreHardwareMonitor (WMI, ≤0.9.4); fixture-tested, not hardware-verified | planned |
| Fan / VRM / chipset sensors | partial | same opt-in mirror (fan RPM, voltage, power); fixture-tested | planned |
| Storage physical inventory + failure prediction | implemented | runtime-dependent (`IOCTL_STORAGE_QUERY_PROPERTY`, `IOCTL_STORAGE_PREDICT_FAILURE`) | planned |
| Storage throughput (read/write bytes/sec) | implemented | runtime-dependent (`IOCTL_DISK_PERFORMANCE` on a `GENERIC_READ` handle; needs a baseline sample) | planned |
| Storage temperature | partial | runtime-dependent; unsupported when drive omits `STORAGE_TEMPERATURE_DATA_DESCRIPTOR` | planned |
| Storage SMART attributes / NVMe health logs | unsupported for standard user | `IOCTL_SMART_GET_VERSION`/`IOCTL_SMART_READ_DATA` attempted; typically `permission_denied` without elevation. Parsed IDs 5/9/12/190/194/197/198/199 when readable. No pass-through is used | planned |
| GPU inventory | implemented | runtime-dependent display-driver registry inventory + DXGI adapter identity | planned |
| GPU utilization + dedicated VRAM | implemented | hardware-verified (`PDH` `\GPU Engine(*)\Utilization Percentage`, `\GPU Adapter Memory(*)\Dedicated Usage`); per-engine %, adapter total = busiest engine, VRAM used bytes/percent; no temperature, clock, fan or power counters exist in PDH | planned |
| Battery charge / AC state | partial | `GetSystemPowerStatus`; desktop systems report unavailable | planned |
| Battery runtime remaining / at full | partial | `GetSystemPowerStatus` `BatteryLifeTime`/`BatteryFullLifeTime`; unknown (`0xFFFFFFFF`) stays unavailable | planned |
| Battery wear / cycle count | unsupported | API does not expose values; no firmware/vendor probe | planned |
| Persisted history (SQLite) | planned | — | planned |
| Alerts | planned | — | planned |

Windows host smoke test: physical storage and GPU inventory returned data. Battery charge and AC state returned `ok`. SMBIOS DIMM inventory returned two populated DDR4 slots. CPU clock returned per-core MHz. Disk throughput returned live bytes/sec after a baseline sample. GPU utilization and dedicated VRAM returned live values from PDH (`3D` engine 25-27% under load, 381 MB / 35.6% of 1 GiB VRAM). SMART attribute read failed with access denied, reported as `unsupported` with the admin-privilege reason. The drive did not expose a temperature descriptor or answer failure prediction. This tests one host, not vendor coverage.

Windows collector version: Go 1.27 toolchain, `golang.org/x/sys v0.51.0` (registry only).
No drivers, no PowerShell, no elevation, and no WMI in the native collector; the only WMI
use is the opt-in LibreHardwareMonitor mirror (`KITSUNE_LHM=1`). Virtual machines report
guest-visible hardware only.

This matrix is engineering status, not a marketing claim of parity with any other tool.
