// Self-check for Dashboard chart logic. Run: node --experimental-strip-types frontend/src/features/Dashboard.check.mjs
// Uses the same deriveSeries the component renders, so a regression in gap,
// missing-value or bounded-history handling fails loudly.
import assert from 'node:assert/strict'
import { appendSample, deriveSeries, toMillis, HISTORY_CAP } from './dashboardChart.ts'

let passed = 0
const ok = (name, fn) => { fn(); passed++; console.log(`ok  ${name}`) }

ok('go nanoseconds parse like milliseconds', () => {
  assert.equal(toMillis('2026-12-12T10:00:00.123456789Z'), Date.parse('2026-12-12T10:00:00.123Z'))
  assert.ok(Number.isNaN(toMillis('0001-01-01T00:00:00Z')))
})

ok('bounded history drops the oldest sample', () => {
  let h = []
  for (let i = 1; i <= 5; i++) h = appendSample(h, { at: i * 1000, value: i, seq: i }, 3)
  assert.deepEqual(h.map((s) => s.seq), [3, 4, 5])
})

ok('out-of-order and duplicate sequences are ignored', () => {
  let h = appendSample([], { at: 1000, value: 10, seq: 5 })
  h = appendSample(h, { at: 2000, value: 99, seq: 4 })
  h = appendSample(h, { at: 1000, value: 99, seq: 5 })
  assert.deepEqual(h.map((s) => s.value), [10])
})

ok('zero is a real value, null breaks the line', () => {
  const base = 1_000_000
  const series = deriveSeries([
    { at: base, value: 40, seq: 1 },
    { at: base + 1000, value: 0, seq: 2 },
    { at: base + 2000, value: null, seq: 3 },
    { at: base + 3000, value: 25, seq: 4 },
  ], 60_000)
  assert.equal(series.stats.count, 3)
  assert.equal(series.stats.min, 0)
  assert.equal(series.stats.latest, 25)
  assert.equal(series.segments.length, 2, 'null splits into two segments')
  assert.ok(series.gapCount >= 1)
  // 0% maps to the bottom (y=100), 100% to the top (y=0).
  assert.equal(series.segments[0][1].y, 100)
  assert.equal(series.segments[1][0].y, 75)
})

ok('time jump larger than 3x the period is a gap', () => {
  const base = 2_000_000
  const samples = Array.from({ length: 6 }, (_, i) => ({ at: base + i * 1000, value: 10 + i, seq: i }))
  samples.push({ at: base + 30_000, value: 60, seq: 99 })
  const series = deriveSeries(samples, 120_000)
  assert.equal(series.segments.length, 2, 'pause splits the series')
  assert.equal(series.gapCount, 1)
})

ok('samples older than the window are clipped', () => {
  const base = 3_000_000
  const series = deriveSeries([
    { at: base - 1000, value: 5, seq: 1 },
    { at: base + 179_000, value: 50, seq: 2 },
    { at: base + 180_000, value: 55, seq: 3 },
  ], 180_000)
  assert.equal(series.stats.count, 2)
  assert.equal(series.stats.min, 50)
})

ok('empty history yields no segments, not a zero line', () => {
  const series = deriveSeries([])
  assert.deepEqual(series.segments, [])
  assert.equal(series.stats.latest, null)
  assert.equal(series.stats.count, 0)
})

ok('constants stay bounded', () => {
  assert.equal(HISTORY_CAP, 300)
})

console.log(`\n${passed} checks passed`)
