// Pure series logic for the dashboard percent charts. Kept free of React so the
// self-check (Dashboard.check.mjs) can execute it in Node.
//
// Values are never synthesized: a missing or invalid reading becomes a null
// sample, which breaks the line instead of drawing a fake zero.

export interface Sample {
  at: number
  value: number | null
  seq: number
}

export interface ChartPoint {
  x: number
  y: number
}

export interface ChartStats {
  latest: number | null
  min: number | null
  max: number | null
  avg: number | null
  count: number
}

export interface ChartSeries {
  segments: ChartPoint[][]
  stats: ChartStats
  gapCount: number
  from: number
  to: number
}

export const HISTORY_CAP = 300
export const WINDOW_MS = 180_000

// A pause of two missed polls at 1 Hz is a gap, not a straight line.
const GAP_FLOOR_MS = 2500

/** Parse an RFC3339 timestamp. Go emits nanosecond fractions; JS wants <= 3. */
export function toMillis(iso: string | null | undefined): number {
  if (!iso || iso.startsWith('0001-')) return Number.NaN
  return Date.parse(iso.replace(/(\.\d{3})\d+/, '$1'))
}

/** Append one sample to bounded history. Out-of-order sequences are ignored. */
export function appendSample(history: Sample[], sample: Sample, cap = HISTORY_CAP): Sample[] {
  if (!Number.isFinite(sample.at)) return history
  const last = history[history.length - 1]
  if (last && sample.seq <= last.seq) return history
  const next = history.length >= cap ? history.slice(history.length - cap + 1) : history.slice()
  next.push(sample)
  return next
}

function median(values: number[]): number {
  if (values.length === 0) return 0
  const sorted = [...values].sort((a, b) => a - b)
  const mid = sorted.length >> 1
  return sorted.length % 2 === 1 ? sorted[mid] : (sorted[mid - 1] + sorted[mid]) / 2
}

/**
 * Build chart geometry for the trailing window ending at the newest sample.
 * Used by the UI and by the self-check.
 */
export function deriveSeries(history: Sample[], windowMs = WINDOW_MS): ChartSeries {
  const valid = history.filter((s) => Number.isFinite(s.at))
  const to = valid.length > 0 ? valid[valid.length - 1].at : 0
  const from = to - windowMs
  const kept = valid.filter((s) => s.at >= from)

  const deltas: number[] = []
  for (let i = 1; i < kept.length; i++) {
    const d = kept[i].at - kept[i - 1].at
    if (d > 0) deltas.push(d)
  }
  const gapMs = Math.max(GAP_FLOOR_MS, median(deltas) * 3)

  const segments: ChartPoint[][] = []
  const values: number[] = []
  let current: ChartPoint[] = []
  let gapCount = 0
  let prevAt: number | null = null
  let latest: number | null = null

  const close = () => {
    if (current.length > 0) {
      segments.push(current)
      current = []
    }
  }

  const span = to - from || 1

  for (const sample of kept) {
    latest = sample.value

    if (sample.value === null || !Number.isFinite(sample.value)) {
      if (current.length > 0) gapCount++
      close()
      prevAt = sample.at
      continue
    }

    values.push(sample.value)

    if (current.length > 0 && prevAt !== null && sample.at - prevAt > gapMs) {
      gapCount++
      close()
    }

    current.push({
      x: ((sample.at - from) / span) * 100,
      y: 100 - Math.min(100, Math.max(0, sample.value)),
    })
    prevAt = sample.at
  }
  close()

  const count = values.length
  return {
    segments,
    gapCount,
    from,
    to,
    stats: {
      latest,
      min: count > 0 ? Math.min(...values) : null,
      max: count > 0 ? Math.max(...values) : null,
      avg: count > 0 ? values.reduce((a, b) => a + b, 0) / count : null,
      count,
    },
  }
}
