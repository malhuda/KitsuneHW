# Architecture

Ports and adapters. `internal/domain` has no imports beyond the standard library plus
`context`/`time`; it never imports Wails, SQL, syscalls or frontend code.

```text
Desktop UI (Wails + React)      CLI (cmd/kitsunehw-cli)
            \                       /
             DesktopService      (direct calls)
                    \             /
                  internal/app  <-- composition root, live state, stats
                        |
        internal/registry + internal/scheduler
                        |
   collector/windows   collector/linux   collector/mock   collector/lhm
                        |
       Win32 / registry      (planned)      deterministic fake   LHM WMI (opt-in)
```

## Data flow

1. `registry.DiscoverAll` calls every provider concurrently with a timeout. Partial results
   and per-provider errors are preserved.
2. `app.Service` builds the immutable device list and a `map[sensorID]*SensorState`.
3. `scheduler` runs one goroutine per provider, polls, applies exponential backoff on error,
   and never overlaps polls for the same provider.
4. Each completed poll updates the newest reading, session statistics and a bounded
   900-point in-memory ring (15 minutes at 1 Hz).
5. Adapters read state. The UI polls `Snapshot()` at 1 Hz and re-renders; collection is
   never paused by the UI pause button.

## Identity rules

- Device ID: stable namespace + category + ordinal (`win:cpu:0`, `win:disk:C:`). Never the
  display name alone.
- Sensor ID: `<deviceID>/<metricKey>.<channel>` e.g. `win:cpu:0/load.core3`.
- Readings carry `status`, `source`, `timestamp` (UTC), `sequence` and an optional `reason`.
  `value` is `null` when unavailable: missing data is never rendered as zero.
- `domain.CounterState` / `Counter32` convert monotonic counters to rates and drop resets
  and wraps instead of emitting spikes.

## Threading

`app.Service.mu` guards devices, sensors, stats and history. Providers guard their own
native handles. The scheduler sink writes under that lock; no native call is made while
holding it.

## Not yet built

SQLite persistence, rollups, alert engine, local HTTP API, GPU adapters, privileged helper.
The contracts were written with those in mind so they can be added without changing the
provider interface.
