import { useEffect, useMemo, useState } from 'react'
import { RotateCcw, Search, Star } from 'lucide-react'
import type { SensorState } from '../../../bindings/kitsunehw/internal/app/models'
import { formatValue } from '../../lib/format'
import type { Locale, T } from '../../i18n'
import { sensorName } from '../../lib/sensorName'

interface Props {
  rows: SensorState[]
  locale: Locale
  t: T
  paused: boolean
  onReset: (sensorId: string) => void
}

type SortKey = 'name' | 'current' | 'min' | 'max' | 'avg'
const FAVS_KEY = 'kitsune.favs'

function readFavs(): Set<string> {
  try {
    const raw = JSON.parse(localStorage.getItem(FAVS_KEY) ?? '[]')
    return new Set(Array.isArray(raw) ? raw.filter((x) => typeof x === 'string') : [])
  } catch { return new Set() }
}

/** Group label derived from the sensor id prefix: win:cpu:0/... -> cpu. */
function groupOf(id: string): string {
  const parts = id.split('/')[0].split(':')
  return parts.length > 1 ? parts[1] : 'other'
}

export default function Sensors({ rows, t, locale, onReset }: Props) {
  const [query, setQuery] = useState('')
  const [sortKey, setSortKey] = useState<SortKey>('name')
  const [asc, setAsc] = useState(true)
  const [group, setGroup] = useState(t.sensors.allGroups)
  const [favOnly, setFavOnly] = useState(false)
  const [showUnavailable, setShowUnavailable] = useState(false)
  const [favs, setFavs] = useState<Set<string>>(readFavs)

  // The palette deep link focuses a sensor by id; scroll the row into view.
  useEffect(() => {
    const onFocus = (e: Event) => {
      const id = (e as CustomEvent<string>).detail
      const row = document.getElementById(`sensor-${id}`)
      if (row) {
        setQuery('')
        setGroup(t.sensors.allGroups)
        setFavOnly(false)
        requestAnimationFrame(() => row.scrollIntoView({ block: 'center', behavior: 'smooth' }))
      }
    }
    window.addEventListener('kitsune:focus-sensor', onFocus)
    return () => window.removeEventListener('kitsune:focus-sensor', onFocus)
  }, [t.sensors.allGroups])

  const groups = useMemo(() => [t.sensors.allGroups, ...Array.from(new Set(rows.map((r) => groupOf(r.Sensor.id)))).sort()], [rows, t.sensors.allGroups])

  const toggleFav = (id: string) => {
    setFavs((prev) => {
      const next = new Set(prev)
      if (next.has(id)) next.delete(id); else next.add(id)
      localStorage.setItem(FAVS_KEY, JSON.stringify([...next]))
      return next
    })
  }

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase()
    const list = rows.filter((r) => {
      if (group !== t.sensors.allGroups && groupOf(r.Sensor.id) !== group) return false
      if (favOnly && !favs.has(r.Sensor.id)) return false
      if (!showUnavailable && (r.Latest.status || 'unavailable') === 'unavailable') return false
      if (!q) return true
      return `${sensorName(r.Sensor, locale)} ${r.Sensor.name} ${r.Sensor.id} ${r.Sensor.deviceId}`.toLowerCase().includes(q)
    })
    const valueOf = (r: SensorState) => {
      switch (sortKey) {
        case 'current': return r.Latest.value ?? Number.NaN
        case 'min': return r.Stats.count ? r.Stats.min : Number.NaN
        case 'max': return r.Stats.count ? r.Stats.max : Number.NaN
        case 'avg': return r.Stats.count ? r.Stats.sum / r.Stats.count : Number.NaN
        default: return Number.NaN
      }
    }
    return [...list].sort((a, b) => {
      if (sortKey === 'name') return (asc ? 1 : -1) * sensorName(a.Sensor, locale).localeCompare(sensorName(b.Sensor, locale), locale)
      const av = valueOf(a)
      const bv = valueOf(b)
      // NaN (unavailable) sorts last regardless of direction: it is not a value.
      if (Number.isNaN(av)) return Number.isNaN(bv) ? 0 : 1
      if (Number.isNaN(bv)) return -1
      return asc ? av - bv : bv - av
    })
  }, [rows, query, sortKey, asc, locale, group, favOnly, showUnavailable, favs, t.sensors.allGroups])

  // Group rows keep the design's section dividers in group order.
  const grouped = useMemo(() => {
    if (sortKey !== 'name') return null
    const out: { key: string; rows: SensorState[] }[] = []
    for (const row of filtered) {
      const key = groupOf(row.Sensor.id)
      const bucket = out[out.length - 1]
      if (bucket && bucket.key === key) bucket.rows.push(row)
      else out.push({ key, rows: [row] })
    }
    return out
  }, [filtered, sortKey])

  const header = (key: SortKey, label: string, extra = '') => (
    <th scope="col" className={`num ${extra}`} aria-sort={sortKey === key ? (asc ? 'ascending' : 'descending') : 'none'}>
      <button type="button" onClick={() => { if (sortKey === key) setAsc(!asc); else { setSortKey(key); setAsc(true) } }} style={{ background: 'none', border: 0, padding: 0, color: 'inherit' }}>
        {label}
      </button>
    </th>
  )

  const row = (r: SensorState) => {
    const unit = r.Sensor.unit
    const status = r.Latest.status || 'unavailable'
    return (
      <tr key={r.Sensor.id} id={`sensor-${r.Sensor.id}`}>
        <td>
          <Star
            role="button"
            tabIndex={0}
            aria-label={r.Sensor.name}
            className={`star ${favs.has(r.Sensor.id) ? 'on' : ''}`}
            onClick={() => toggleFav(r.Sensor.id)}
            onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); toggleFav(r.Sensor.id) } }}
            style={{ verticalAlign: 'middle', marginRight: 8 }}
          />
          <span style={{ display: 'inline-block', verticalAlign: 'middle', maxWidth: 260 }}>
            <button type="button" className="sensor-name" title={r.Sensor.id}>{sensorName(r.Sensor, locale)}</button>
            <span className="sensor-id" title={r.Sensor.id}>{r.Sensor.id}</span>
          </span>
        </td>
        <td className="muted">{groupOf(r.Sensor.id)}</td>
        <td className={`num ${status === 'ok' ? 'accent' : ''}`}>{formatValue(r.Latest.value, unit)}</td>
        <td className="num muted">{r.Stats.count ? formatValue(r.Stats.min, unit) : '—'}</td>
        <td className="num muted">{r.Stats.count ? formatValue(r.Stats.max, unit) : '—'}</td>
        <td className="num muted">{r.Stats.count ? formatValue(r.Stats.sum / r.Stats.count, unit) : '—'}</td>
        <td>
          <span className={`status-cell ${status === 'ok' ? 'ok' : status === 'unavailable' || status === 'stale' ? 'warn' : 'bad'}`}>
            <span className="dot" style={{ background: 'currentColor' }} /> {t.statuses[status as keyof T['statuses']] ?? t.statuses.unknown}
          </span>
          {status !== 'ok' && r.Latest.reason && <small className="sensor-reason">{r.Latest.reason}</small>}
        </td>
        <td style={{ textAlign: 'right' }}>
          <button type="button" className="btn ghost" onClick={() => onReset(r.Sensor.id)} title={t.sensors.resetTooltip} style={{ minHeight: 26, padding: '2px 6px' }}>
            <RotateCcw aria-hidden style={{ width: 12, height: 12 }} />
          </button>
        </td>
      </tr>
    )
  }

  return (
    <div>
      <div className="pagehead">
        <div>
          <div className="label" style={{ marginBottom: 3 }}>{t.common.systemWorkspace}</div>
          <h1>{t.sensors.title}</h1>
          <p>{t.sensors.subtitle}</p>
        </div>
        <span className="tag">{filtered.length} / {rows.length}</span>
      </div>

      <section className="panel">
        <div className="toolbar">
          <label className="row grow" style={{ gap: 6, border: '1px solid var(--line)', borderRadius: 8, background: 'var(--surface)', padding: '0 10px', minHeight: 36 }}>
            <Search aria-hidden style={{ width: 14, height: 14, color: 'var(--sub)', flex: 'none' }} />
            <input
              type="search"
              className="grow"
              style={{ border: 0, background: 'transparent', minHeight: 34, outline: 'none' }}
              placeholder={t.sensors.searchPlaceholder}
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              aria-label={t.sensors.searchPlaceholder}
            />
          </label>
          <select className="field" aria-label={t.sensors.group} value={group} onChange={(e) => setGroup(e.target.value)}>
            {groups.map((g) => <option key={g} value={g}>{g}</option>)}
          </select>
          <select className="field" aria-label={t.sensors.sortGroup} value={sortKey} onChange={(e) => setSortKey(e.target.value as SortKey)}>
            <option value="name">{t.sensors.sortName}</option>
            <option value="current">{t.sensors.current}</option>
            <option value="min">{t.sensors.min}</option>
            <option value="max">{t.sensors.max}</option>
            <option value="avg">{t.sensors.avg}</option>
          </select>
          <button type="button" className={`btn ${favOnly ? 'primary' : ''}`} onClick={() => setFavOnly(!favOnly)} aria-pressed={favOnly}>
            <Star aria-hidden /> {t.sensors.favorites}
          </button>
          <button type="button" className={`btn ${showUnavailable ? 'primary' : ''}`} onClick={() => setShowUnavailable(!showUnavailable)} aria-pressed={showUnavailable}>
            {showUnavailable ? t.sensors.hideUnavailable : t.sensors.showUnavailable}
          </button>
        </div>
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th scope="col" style={{ minWidth: 260 }}>{t.sensors.name}</th>
                <th scope="col">{t.sensors.group}</th>
                {header('current', t.sensors.current)}
                {header('min', t.sensors.min)}
                {header('max', t.sensors.max)}
                {header('avg', t.sensors.avg)}
                <th scope="col">{t.sensors.status}</th>
                <th scope="col" style={{ width: 44 }}><span className="sr-only">{t.sensors.resetTooltip}</span></th>
              </tr>
            </thead>
            <tbody>
              {grouped
                ? grouped.map((bucket) => (
                  <GroupRows key={bucket.key} label={bucket.key} count={bucket.rows.length}>
                    {bucket.rows.map(row)}
                  </GroupRows>
                ))
                : filtered.map(row)}
              {filtered.length === 0 && (
                <tr><td colSpan={8} className="empty">{rows.length === 0 ? t.sensors.empty : t.sensors.emptyFilter}</td></tr>
              )}
            </tbody>
          </table>
        </div>
      </section>
    </div>
  )
}

function GroupRows({ label, count, children }: { label: string; count: number; children: React.ReactNode }) {
  return (
    <>
      <tr className="group-row"><td colSpan={8}>{label} <span className="muted">· {count}</span></td></tr>
      {children}
    </>
  )
}
