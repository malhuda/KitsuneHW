// Threshold alerts over live readings. Thresholds persist in browser storage
// and are shared between Settings and Dashboard through a window event. Values
// are only compared when the reading is actually ok; unavailable never triggers.
import type { SensorState } from '../../bindings/kitsunehw/internal/app/models'
import type { Locale } from '../i18n'

export type Alert = { id: string; severity: 'warn' | 'critical'; text: string }

export type AlertThresholds = {
  cpu: number
  mem: number
  diskFree: number
  battery: number
  temp: number
}

export const THRESHOLDS_KEY = 'kitsune.alerts.thresholds'

export const DEFAULT_THRESHOLDS: AlertThresholds = { cpu: 95, mem: 95, diskFree: 5, battery: 15, temp: 70 }

// Bands keep a stored value usable: percentages stay 0..100, temperature 0..150.
const BANDS: Record<keyof AlertThresholds, [number, number]> = {
  cpu: [1, 100], mem: [1, 100], diskFree: [0, 100], battery: [0, 100], temp: [1, 150],
}

/** Merge unknown stored data onto defaults and clamp every field into its band. */
export function normalizeThresholds(raw: unknown): AlertThresholds {
  const out = { ...DEFAULT_THRESHOLDS }
  if (!raw || typeof raw !== 'object') return out
  for (const key of Object.keys(out) as (keyof AlertThresholds)[]) {
    const v = (raw as Record<string, unknown>)[key]
    const [lo, hi] = BANDS[key]
    if (typeof v === 'number' && Number.isFinite(v)) out[key] = Math.min(hi, Math.max(lo, v))
  }
  return out
}

export function parseThresholds(json: string | null): AlertThresholds {
  if (!json) return { ...DEFAULT_THRESHOLDS }
  try {
    return normalizeThresholds(JSON.parse(json))
  } catch {
    return { ...DEFAULT_THRESHOLDS }
  }
}

export function serializeThresholds(thresholds: AlertThresholds): string {
  return JSON.stringify(normalizeThresholds(thresholds))
}

const copy = {
  en: {
    cpu: (v: number) => `CPU load ${v.toFixed(0)}%`,
    mem: (v: number) => `Memory ${v.toFixed(0)}% in use`,
    disk: (v: number) => `Disk nearly full, ${v.toFixed(0)}% free`,
    battery: (v: number) => `Battery ${v.toFixed(0)}%, not charging`,
    temp: (v: number) => `Drive temperature ${v.toFixed(0)} °C`,
  },
  id: {
    cpu: (v: number) => `Beban CPU ${v.toFixed(0)}%`,
    mem: (v: number) => `Memori terpakai ${v.toFixed(0)}%`,
    disk: (v: number) => `Disk hampir penuh, sisa ${v.toFixed(0)}%`,
    battery: (v: number) => `Baterai ${v.toFixed(0)}%, tidak mengisi`,
    temp: (v: number) => `Suhu drive ${v.toFixed(0)} °C`,
  },
  ja: {
    cpu: (v: number) => `CPU 使用率 ${v.toFixed(0)}%`,
    mem: (v: number) => `メモリ使用率 ${v.toFixed(0)}%`,
    disk: (v: number) => `ディスク残量 ${v.toFixed(0)}%`,
    battery: (v: number) => `バッテリー ${v.toFixed(0)}%、充電なし`,
    temp: (v: number) => `ドライブ温度 ${v.toFixed(0)} °C`,
  },
} as const

const ok = (r: SensorState) => r.Latest.status === 'ok' && typeof r.Latest.value === 'number'
const num = (r: SensorState) => r.Latest.value as number

export function evaluateAlerts(rows: SensorState[], locale: Locale, thresholds: AlertThresholds = DEFAULT_THRESHOLDS): Alert[] {
  const c = copy[locale] ?? copy.en
  const limit = normalizeThresholds(thresholds)
  const out: Alert[] = []
  const add = (id: string, severity: Alert['severity'], text: string) => {
    if (!out.some((a) => a.id === id)) out.push({ id, severity, text })
  }
  for (const r of rows) {
    if (!ok(r)) continue
    const v = num(r)
    const id = r.Sensor.id
    if (id.endsWith('/load.total') && v >= limit.cpu) add('cpu', 'warn', c.cpu(v))
    if (id.includes('/used.percent') && v >= limit.mem) add('mem', 'warn', c.mem(v))
    if (id.endsWith('/free.percent') && v <= limit.diskFree) add(id, 'critical', c.disk(v))
    if (id.endsWith('/charge.percent') && v <= limit.battery) {
      const ac = rows.find((x) => x.Sensor.id.endsWith('/ac.online'))
      if (ac && ok(ac) && num(ac) === 0) add('battery', 'warn', c.battery(v))
    }
    if (id.endsWith('/temp.composite') && v >= limit.temp) add(id, 'critical', c.temp(v))
  }
  return out.slice(0, 4)
}
