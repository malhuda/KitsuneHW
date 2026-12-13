// Coverage summaries for the dashboard. Pure so Dashboard.check.mjs can test
// the status rules that used to call a fully failing category "partial".
import type { SensorState } from '../../bindings/kitsunehw/internal/app/models'

export type CoverageTone = 'ok' | 'warn' | 'idle'
export type CoverageState = 'available' | 'partial' | 'unavailable'

export interface ChannelSummary {
  ok: number
  total: number
  source: string
  reason?: string
}

const live = (r: SensorState) => r.Latest.status === 'ok' && r.Latest.value !== null

/**
 * One channel per device metric. free.percent and free.bytes describe the same
 * volume and load.total plus load.coreN the same CPU, so counting raw sensors
 * would inflate the denominator with derived readings.
 */
export function summarizeCoverage(list: SensorState[]): ChannelSummary {
  const channels = new Map<string, SensorState[]>()
  for (const r of list) {
    const key = `${r.Sensor.deviceId}|${r.Sensor.metricKey}`
    const group = channels.get(key)
    if (group) group.push(r)
    else channels.set(key, [r])
  }
  return {
    ok: [...channels.values()].filter((group) => group.some(live)).length,
    total: channels.size,
    source: [...new Set(list.map((r) => r.Sensor.source).filter(Boolean))].slice(0, 3).join(', '),
    reason: list.find((r) => r.Latest.status !== 'ok' && r.Latest.reason)?.Latest.reason,
  }
}

/** A category with declared channels but none live is unavailable, not partial. */
export function coverageState(ok: number, total: number): { state: CoverageState; tone: CoverageTone } {
  if (total === 0) return { state: 'unavailable', tone: 'idle' }
  if (ok === 0) return { state: 'unavailable', tone: 'warn' }
  if (ok < total) return { state: 'partial', tone: 'warn' }
  return { state: 'available', tone: 'ok' }
}
