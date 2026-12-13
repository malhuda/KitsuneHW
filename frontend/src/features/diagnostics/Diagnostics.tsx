import { useCallback, useEffect, useState } from 'react'
import { RefreshCw } from 'lucide-react'
import type { ProviderHealth } from '../../../bindings/kitsunehw/internal/app/models'
import type { Capability } from '../../../bindings/kitsunehw/internal/domain/models'
import { Capabilities, ProviderHealth as getHealth, DiscoveryErrors } from '../../../bindings/kitsunehw/desktopservice'
import type { Locale, T } from '../../i18n'

interface Props {
  t: T
  locale: Locale
}

async function load() {
  const [health, caps, errors] = await Promise.all([getHealth(), Capabilities(), DiscoveryErrors()])
  return { health, caps, errors }
}

export default function Diagnostics({ t, locale }: Props) {
  const [health, setHealth] = useState<ProviderHealth[]>([])
  const [caps, setCaps] = useState<Capability[]>([])
  const [errors, setErrors] = useState<string[]>([])
  const [error, setError] = useState<string | null>(null)
  const [loaded, setLoaded] = useState(false)

  const refresh = useCallback(() => load()
    .then((r) => { setHealth(r.health ?? []); setCaps(r.caps ?? []); setErrors(r.errors ?? []); setError(null); setLoaded(true) })
    .catch((e) => setError(e instanceof Error ? e.message : String(e))), [])

  useEffect(() => {
    refresh()
    const timer = setInterval(refresh, 5000)
    return () => clearInterval(timer)
  }, [refresh])

  const groups = ['ok', 'partial', 'unsupported', 'other'] as const
  const bucket = (c: Capability) => {
    if (c.status === 'ok') return 'ok'
    if (c.status === 'unsupported' || c.status === 'permission_denied') return 'unsupported'
    if (c.status === 'unavailable' || c.status === 'stale') return 'partial'
    return 'other'
  }
  const counts = { ok: 0, partial: 0, unsupported: 0, other: 0 }
  for (const c of caps) counts[bucket(c)]++

  const label = { ok: t.statuses.ok, partial: t.statuses.unavailable, unsupported: t.statuses.unsupported, other: t.statuses.unknown }

  return (
    <div>
      <div className="pagehead">
        <div>
          <div className="label" style={{ marginBottom: 3 }}>{t.common.systemWorkspace}</div>
          <h1>{t.diagnostics.title}</h1>
          <p>{t.diagnostics.subtitle}</p>
        </div>
        <div className="row wrap">
          <button type="button" className="btn" onClick={refresh}><RefreshCw aria-hidden /> {t.diagnostics.recheck}</button>
        </div>
      </div>

      {error && <div className="notice" style={{ color: 'var(--red)', borderColor: 'var(--red)' }}>{error}</div>}

      <div className="stats" style={{ marginBottom: 16 }}>
        {groups.map((g) => (
          <div className="panel stat" key={g}>
            <div className="stat-top">
              <span>{label[g]}</span>
              <span className={`stat-icon ${g === 'ok' ? 'green' : g === 'partial' ? 'amber' : ''}`}>
                <span className="dot" style={{ background: 'currentColor' }} />
              </span>
            </div>
            <div className="stat-value tabular">{counts[g]}</div>
            <div className="stat-foot">{t.common.capabilities}</div>
          </div>
        ))}
      </div>

      <div className="overview-grid">
        <section className="panel">
          <div className="panel-head">
            <div><h2>{t.diagnostics.provider}</h2><p>{t.diagnostics.recheckHint}</p></div>
          </div>
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th scope="col">{t.diagnostics.provider}</th>
                  <th scope="col">{t.diagnostics.lastPoll}</th>
                  <th scope="col">{t.diagnostics.lastSuccess}</th>
                  <th scope="col" className="num">{t.diagnostics.latency}</th>
                  <th scope="col" className="num">{t.diagnostics.errors}</th>
                </tr>
              </thead>
              <tbody>
                {health.map((h) => (
                  <tr key={h.id}>
                    <td className="mono" style={{ fontSize: 11 }}>{h.id}</td>
                    <td className="muted">{fmt(h.lastPoll, locale)}</td>
                    <td className="muted">{fmt(h.lastSuccess, locale)}</td>
                    <td className="num">{h.lastLatency ? `${(Number(h.lastLatency) / 1e6).toFixed(1)} ms` : '—'}</td>
                    <td className={`num ${h.errors ? 'red' : ''}`}>{h.errors}</td>
                  </tr>
                ))}
                {health.length === 0 && <tr><td colSpan={5} className="empty">{loaded ? t.diagnostics.noProviders : t.common.loading}</td></tr>}
              </tbody>
            </table>
          </div>
        </section>

        <section className="panel">
          <div className="panel-head"><div><h2>{t.diagnostics.capabilities}</h2><p>{t.common.capabilities}</p></div></div>
          <div className="status-list" style={{ maxHeight: 420, overflow: 'auto' }}>
            {caps.map((c) => {
              const b = bucket(c)
              return (
                <div className="status-line" key={c.id} style={{ alignItems: 'flex-start' }}>
                  <span className={`dot ${b === 'ok' ? '' : 'paused'}`} style={{ marginTop: 6, background: b === 'ok' ? 'var(--green)' : b === 'unsupported' ? 'var(--muted)' : 'var(--amber)' }} />
                  <div className="grow">
                    <strong className="mono" style={{ fontSize: 11, overflowWrap: 'anywhere' }}>{c.id}</strong>
                    {c.reason && <small>{c.reason}</small>}
                  </div>
                  <span className={`tag ${b === 'ok' ? 'green' : ''}`} style={{ fontSize: 9 }}>{t.statuses[c.status as keyof T['statuses']] ?? t.statuses.unknown}</span>
                </div>
              )
            })}
            {caps.length === 0 && <p className="empty">{loaded ? t.diagnostics.noCapabilities : t.common.loading}</p>}
          </div>
        </section>
      </div>

      {errors.length > 0 && (
        <section className="panel" style={{ marginTop: 16 }}>
          <div className="panel-head"><h2>{t.diagnostics.discoveryErrors}</h2></div>
          <ul style={{ padding: 16, margin: 0, listStyle: 'none', display: 'grid', gap: 6 }}>
            {errors.map((e, i) => <li key={i} className="mono" style={{ fontSize: 11, color: 'var(--red)', overflowWrap: 'anywhere' }}>{e}</li>)}
          </ul>
        </section>
      )}
    </div>
  )
}

function fmt(iso: string, locale: Locale): string {
  if (!iso || iso.startsWith('0001-')) return '—'
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? '—' : d.toLocaleTimeString(locale === 'id' ? 'id-ID' : locale === 'ja' ? 'ja-JP' : 'en-US')
}
