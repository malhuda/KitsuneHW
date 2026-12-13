# Security

## Defaults

- Read-only with respect to hardware. No overclocking, fan control, register writes,
  self-tests or firmware operations.
- No elevation. Everything runs as a standard user.
- No network access. No telemetry, no update checker, no CDN; all assets are bundled.
- The optional LibreHardwareMonitor mirror (`KITSUNE_LHM=1`) is read-only: it queries the
  `root\LibreHardwareMonitor` WMI namespace a user-run LibreHardwareMonitor publishes. It
  installs nothing, writes nothing and needs no elevation. Off by default.
- No shell execution and no generic OS or file API exposed to JavaScript. The desktop
  exposes exactly the methods on `DesktopService`.
- Exports redact serial numbers, MAC/IP addresses and host names unless the caller
  explicitly opts out. CSV cells that begin with `=`, `+`, `-`, `@`, tab or CR are prefixed
  with `'` to prevent spreadsheet formula injection.

## Threat model in scope

| Threat | Mitigation |
|---|---|
| Malicious device strings (NIC descriptions, BIOS strings) | Rendered as text only, never HTML; length-checked before slicing native buffers |
| Malformed native structures | Fixed offsets validated against buffer length; invalid rows skipped |
| Counter reset / wrap causing false spikes | Dropped by `CounterState` / `Counter32` |
| CSV formula injection via device name | `escapeFormula` |
| Path traversal in export | Export path is derived from the user config dir; no frontend-supplied path |
| Frontend compromise | Narrow typed bindings only, no command or file access |

## Not yet applicable

HTTP API, privileged helper processes, vendor SDK loading and SQLite are not implemented, so
their trust boundaries are not yet open.

## Reporting

This is a personal hardware-inventory project. Do not attach machine serial numbers or full
diagnostic dumps to public issues; use redacted reports.
