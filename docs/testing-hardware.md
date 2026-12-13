# Hardware testing

Record honest evidence. A fixture test is not hardware verification.

## Reference machine (current evidence)

| Field | Value |
|---|---|
| CPU | AMD Ryzen 5 PRO 4650U (12 logical processors) |
| Board | LENOVO 20UGS3NX00 |
| OS | Windows 10 IoT Enterprise LTSC 2024, build from `RtlGetVersion` |
| GPU | AMD Radeon(TM) Graphics (integrated, PCI `1002:1636`, LUID `0x10646`) |
| Disks | 1 NTFS volume (C:) |
| Network | Realtek PCIe GbE, Realtek RTL8852AE Wi-Fi 6, Hyper-V/Wi-Fi Direct virtual adapters |
| Mode | Standard user, no elevation |

Verified: CPU load responds to load, memory used changes, free space matches Explorer, RX/TX
changes with traffic, uptime increases monotonically at 1 Hz. GPU utilization and dedicated VRAM
return live values from PDH: the 3D engine read 25-27% under load, and dedicated VRAM read
381 MB of the 1 GiB registry-reported adapter memory (`Get-Counter` reports the same counters
independently).

## How to verify a metric

1. Run `./bin/kitsunehw-cli.exe sensors --once --format json` twice a few seconds apart.
2. Compare against a documented reference (Task Manager for load, Explorer for free space,
   `ping`/download for network). Same unit, same physical sensor, same time window.
3. Record tolerances per metric. Do not demand exact equality across tools: CPU load is
   sampling-window dependent and network deltas depend on interval.

## GitHub Actions smoke tests

The `CI` workflow runs native collector tests and samples real runner readings on Windows, Linux, and macOS. GitHub-hosted runners may not expose batteries, fans, temperatures, or discrete GPUs. A successful run verifies the collector can start and sample on that runner; it does not establish physical-device coverage. Use the procedure above for physical validation.

## Still needed

- Intel and AMD hybrid CPUs
- NVIDIA (NVML) and AMD (ADLX) discrete GPUs
- NVMe and SATA drives for SMART
- Battery / AC adapter laptops
- Linux (sysfs/hwmon) machines
- Multi-GPU and hotplug scenarios
- Suspend/resume rate-baseline invalidation
- Driver-absent and permission-loss paths
