const displayLanguage = () => document.documentElement.lang || navigator.language

function number(v: number, digits: number) {
  return new Intl.NumberFormat(displayLanguage(), { maximumFractionDigits: digits }).format(v)
}

export function formatValue(v: number | null | undefined, unit: string): string {
  if (v == null || !Number.isFinite(v)) return '—'
  if (unit === 'B' || unit === 'B/s') return formatBytes(v) + (unit === 'B/s' ? '/s' : '')
  if (unit === 's') return formatDuration(v)
  const abs = Math.abs(v)
  return `${number(v, abs >= 100 ? 0 : abs >= 10 ? 1 : 2)}${unit === '%' ? '%' : ' ' + unit}`
}

export function formatBytes(bytes: number): string {
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB']
  let i = 0
  let n = bytes
  while (Math.abs(n) >= 1024 && i < units.length - 1) { n /= 1024; i++ }
  return `${number(n, 2)} ${units[i]}`
}

export function formatDuration(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds))
  const parts: [number, string][] = [[Math.floor(s/86400), 'day'], [Math.floor(s/3600)%24, 'hour'], [Math.floor(s/60)%60, 'minute'], [s%60, 'second']]
  const start = parts.findIndex(([v]) => v > 0)
  return parts.slice(start < 0 ? 3 : start).slice(0, 2).map(([v, unit]) => new Intl.NumberFormat(displayLanguage(), { style: 'unit', unit, unitDisplay: 'short' }).format(v)).join(' ')
}

export function formatTime(iso: string | null | undefined): string {
  if (!iso || iso.startsWith('0001-')) return '—'
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? '—' : d.toLocaleString(displayLanguage())
}

export function statusColor(status: string): string {
  switch (status) {
    case 'ok': return 'text-ok'
    case 'stale': case 'unavailable': return 'text-warn'
    case 'error': case 'permission_denied': return 'text-critical'
    default: return 'text-muted'
  }
}
