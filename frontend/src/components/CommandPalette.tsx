import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { ArrowRight, Search } from 'lucide-react'
import type { SensorState } from '../../bindings/kitsunehw/internal/app/models'
import type { Locale, T } from '../i18n'
import { sensorName } from '../lib/sensorName'

interface Props {
  open: boolean
  onClose: () => void
  t: T
  locale: Locale
  rows: SensorState[]
  pageLabels: Record<string, string>
  onPage: (page: string) => void
  onSensor: (sensorId: string) => void
}

/** Ctrl+K palette: filter pages and sensors, keyboard first, pointer optional. */
export default function CommandPalette({ open, onClose, t, locale, rows, pageLabels, onPage, onSensor }: Props) {
  const [query, setQuery] = useState('')
  const [active, setActive] = useState(0)

  const results = useMemo(() => {
    const q = query.trim().toLowerCase()
    const pages = Object.entries(pageLabels).filter(([, label]) => !q || label.toLowerCase().includes(q))
    const sensors = q
      ? rows.filter((r) => `${sensorName(r.Sensor, locale)} ${r.Sensor.name} ${r.Sensor.deviceId}`.toLowerCase().includes(q)).slice(0, 8)
      : rows.slice(0, 6)
    return { pages, sensors }
  }, [query, pageLabels, rows, locale])

  const total = results.pages.length + results.sensors.length
  const dialogRef = useRef<HTMLDialogElement>(null)
  useLayoutEffect(() => {
    const dialog = dialogRef.current
    if (!open || !dialog) return
    dialog.showModal()
    return () => dialog.close()
  }, [open])

  useEffect(() => { setActive(0) }, [query, open])
  useEffect(() => {
    if (!open) setQuery('')
  }, [open])

  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'ArrowDown') { e.preventDefault(); setActive((v) => Math.max(0, Math.min(total - 1, v + 1))) }
      if (e.key === 'ArrowUp') { e.preventDefault(); setActive((v) => Math.max(0, v - 1)) }
      if (e.key === 'Enter' && e.target instanceof HTMLInputElement && !e.isComposing) {
        e.preventDefault()
        const pageItem = results.pages[active]
        if (pageItem) { onPage(pageItem[0]); return }
        const sensor = results.sensors[active - results.pages.length]
        if (sensor) onSensor(sensor.Sensor.id)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [open, active, total, results, onPage, onSensor, onClose])

  if (!open) return null

  return (
      <dialog ref={dialogRef} className="search-dialog" aria-label={t.common.searchTrigger}
        onCancel={(event) => { event.preventDefault(); onClose() }}
        onClick={(event) => {
          if (event.target !== event.currentTarget) return
          const box = event.currentTarget.getBoundingClientRect()
          if (event.clientX < box.left || event.clientX > box.right || event.clientY < box.top || event.clientY > box.bottom) onClose()
        }}>
        <div className="row" style={{ padding: '12px 14px', borderBottom: '1px solid var(--line)' }}>
          <Search aria-hidden style={{ width: 15, height: 15, color: 'var(--muted)' }} />
          <input
            autoFocus
            className="grow"
            style={{ border: 0, background: 'transparent', minHeight: 30, outline: 'none' }}
            placeholder={t.common.searchTrigger}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            aria-label={t.common.searchTrigger}
          />
          <kbd>esc</kbd>
        </div>
        <div className="modal-body">
          <div className="command-list">
            {results.pages.map(([key, label], i) => (
              <button
                key={key}
                type="button"
                className="btn"
                style={i === active ? { borderColor: 'var(--accent)', color: 'var(--accent)' } : undefined}
                onClick={() => onPage(key)}
              >
                <span className="grow">{label}</span>
                <ArrowRight aria-hidden />
              </button>
            ))}
            {results.sensors.map((r, i) => {
              const index = results.pages.length + i
              return (
                <button
                  key={r.Sensor.id}
                  type="button"
                  className="btn"
                  style={index === active ? { borderColor: 'var(--accent)', color: 'var(--accent)' } : undefined}
                  onClick={() => onSensor(r.Sensor.id)}
                >
                  <span className="grow" style={{ overflow: 'hidden', textOverflow: 'ellipsis' }}>{sensorName(r.Sensor, locale)}</span>
                  <small className="mono">{r.Sensor.deviceId}</small>
                </button>
              )
            })}
            {total === 0 && <p className="empty">{t.common.noData}</p>}
          </div>
        </div>
      </dialog>
  )
}
