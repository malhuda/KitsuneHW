import { useCallback, useEffect, useState } from 'react'
import {
  Activity, Boxes, ChartNoAxesCombined, Download, FileText, Info, Menu, Moon, Pause, Play,
  Radio, Search, Settings2, Stethoscope, Sun, X,
} from 'lucide-react'
import {
  AppendLogSnapshot, ExportReport, IsDemo, ListDevices, ResetStatistics, StartLogging, StopLogging,
} from '../bindings/kitsunehw/desktopservice'
import type { Device } from '../bindings/kitsunehw/internal/domain/models'
import { usePreferences } from './hooks/usePreferences'
import { useSnapshot } from './hooks/useSnapshot'
import type { Locale } from './i18n'
import Dashboard from './features/Dashboard'
import Settings from './features/Settings'
import Sensors from './features/sensors/Sensors'
import Hardware from './features/hardware/Hardware'
import Diagnostics from './features/diagnostics/Diagnostics'
import About from './features/About'
import CommandPalette from './components/CommandPalette'
import { pushToast, useToasts } from './lib/toast'

const pages = ['overview', 'hardware', 'sensors', 'diagnostics', 'settings', 'about'] as const
type Page = (typeof pages)[number]
const icons = [ChartNoAxesCombined, Boxes, Activity, Stethoscope, Settings2, Info]

const chrome = {
  en: {
    pause: 'Pause display', resume: 'Resume display', paused: 'Display paused', live: 'Live readings',
    logging: 'Recording', startLog: 'Start logging', logSaved: 'Log saved', export: 'Export report',
    exportDone: 'Report saved', theme: 'Toggle theme', settings: 'Settings',
    osUnknown: 'This machine',
  },
  id: {
    pause: 'Jeda tampilan', resume: 'Lanjutkan tampilan', paused: 'Tampilan dijeda', live: 'Pembacaan langsung',
    logging: 'Merekam', startLog: 'Mulai rekam', logSaved: 'Log tersimpan', export: 'Ekspor laporan',
    exportDone: 'Laporan tersimpan', theme: 'Ganti tema', settings: 'Pengaturan',
    osUnknown: 'Mesin ini',
  },
  ja: {
    pause: '表示を一時停止', resume: '表示を再開', paused: '表示を一時停止中', live: 'リアルタイム測定',
    logging: '記録中', startLog: '記録を開始', logSaved: 'ログを保存しました', export: 'レポート出力',
    exportDone: 'レポートを保存しました', theme: 'テーマ切替', settings: '設定',
    osUnknown: 'このマシン',
  },
} satisfies Record<Locale, Record<string, string>>

const formats = ['csv', 'json', 'html', 'text'] as const

export default function App() {
  const prefs = usePreferences()
  const { t, locale, theme, setTheme } = prefs
  const text = chrome[locale]
  const [page, navigate] = useState<Page>('overview')
  const [menuOpen, setMenuOpen] = useState(false)
  const [paletteOpen, setPaletteOpen] = useState(false)
  const [paused, pause] = useState(false)
  const [devices, setDevices] = useState<Device[]>([])
  const [demo, setDemo] = useState(false)
  const [format, setFormat] = useState<(typeof formats)[number]>('csv')
  const [logPath, setLogPath] = useState('')
  const [logoBroken, setLogoBroken] = useState(false)
  const { rows, error, refresh } = useSnapshot(paused)
  const toasts = useToasts()

  const status = paused ? text.paused : error ? t.statuses.error : rows.length ? text.live : t.common.loading

  useEffect(() => {
    let alive = true
    const load = () => Promise.all([ListDevices(), IsDemo()])
      .then(([d, m]) => { if (alive) { setDevices(d ?? []); setDemo(m) } })
      .catch((e) => { if (alive) pushToast(String(e), true) })
    load()
    const timer = setInterval(load, 10000)
    return () => { alive = false; clearInterval(timer) }
  }, [])

  useEffect(() => {
    if (!logPath || paused) return
    AppendLogSnapshot().catch((e) => pushToast(String(e), true))
  }, [rows, logPath, paused])

  const exportReport = useCallback(async () => {
    try {
      pushToast(`${text.exportDone}: ${await ExportReport(format)}`)
    } catch (e) { pushToast(String(e), true) }
  }, [format, text.exportDone])

  const toggleLog = useCallback(async () => {
    try {
      if (logPath) {
        const [path, count] = await StopLogging()
        setLogPath('')
        pushToast(`${text.logSaved}: ${path} (${count})`)
      } else {
        setLogPath(await StartLogging())
      }
    } catch (e) { pushToast(String(e), true) }
  }, [logPath, text.logSaved])

  const go = (next: Page) => { navigate(next); setMenuOpen(false) }
  useEffect(() => {
    const openSearch = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault()
        setPaletteOpen(true)
      }
    }
    window.addEventListener('keydown', openSearch)
    return () => window.removeEventListener('keydown', openSearch)
  }, [])
  const dark = theme === 'dark'
  const host = devices.find((d) => d.category === 'os')?.displayName || text.osUnknown

  return (
    <div className="shell">
      <div className={`overlay ${menuOpen ? 'open' : ''}`} onClick={() => setMenuOpen(false)} aria-hidden />
      <aside className={`sidebar ${menuOpen ? 'open' : ''}`}>
        <div className="brand">
          {logoBroken
            ? <span className="logo-tile"><strong>KH</strong></span>
            : <img src="/logo.png" alt="KitsuneHW icon" onError={() => setLogoBroken(true)} />}
          <div>
            <strong>Kitsune<span className="accent">HW</span></strong>
            <small>{t.tagline}</small>
          </div>
        </div>

        <div className="nav-label label">{t.common.workspace}</div>
        <nav className="nav" aria-label={t.common.workspace}>
          {pages.map((p, i) => {
            const Icon = icons[i]
            const current = page === p
            return (
              <button
                key={p}
                type="button"
                className={current ? 'active' : ''}
                aria-current={current ? 'page' : undefined}
                onClick={() => go(p)}
              >
                <Icon aria-hidden />
                <span>{t.nav[p]}</span>
                {p === 'sensors' && rows.length > 0 && <span className="count">{rows.length}</span>}
              </button>
            )
          })}
        </nav>

        <div className="side-bottom">
          <div className="host">
            <div className="row">
              <div className="host-icon"><Radio aria-hidden /></div>
              <div className="grow">
                <strong style={{ display: 'block', fontSize: 12, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }} title={host}>
                  {t.common.localWorkstation}
                </strong>
                <small style={{ display: 'block', fontSize: 10, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }} title={host}>{host}</small>
              </div>
            </div>
            <div className="row between" style={{ marginTop: 12, fontSize: 11 }}>
              <span className="muted">{t.common.collector}</span>
              <span className={paused || error ? 'amber' : 'green'}>
                <span className={`dot ${paused ? 'paused' : ''}`} /> {status}
              </span>
            </div>
          </div>
          <div className="row between sidefoot">
            <span>v0.1.0</span>
            <span className="mono">{rows.length} {t.common.sensorsCount}</span>
          </div>
        </div>
      </aside>

      <main className="main">
        <header className="topbar">
          <div className="row">
            <button type="button" className="btn icon mobile-only" onClick={() => setMenuOpen(true)} aria-label={t.common.menu}>
              <Menu aria-hidden />
            </button>
            <div className="crumb">
              <span className="desktop-only">{t.common.systemWorkspace} &nbsp;/&nbsp; </span>
              <strong style={{ color: 'var(--text)' }}>{t.nav[page]}</strong>
            </div>
          </div>
          <div className="row">
            <button type="button" className="btn search-trigger" onClick={() => setPaletteOpen(true)} aria-label={t.common.searchTrigger}>
              <Search aria-hidden />
              <span>{t.common.searchTrigger}</span>
              <kbd>Ctrl K</kbd>
            </button>
            <div className="row" style={{ gap: 8 }}>
              <button type="button" className="btn" onClick={() => pause(!paused)} aria-pressed={paused} aria-label={paused ? text.resume : text.pause} title={paused ? text.resume : text.pause}>
                {paused ? <Play aria-hidden /> : <Pause aria-hidden />}
                <span className="desktop-only">{paused ? text.resume : text.pause}</span>
              </button>
              <button
                type="button"
                className="btn"
                onClick={toggleLog}
                aria-pressed={Boolean(logPath)}
                aria-label={logPath ? text.logging : text.startLog}
                title={logPath ? text.logging : text.startLog}
                style={logPath ? { color: 'var(--red)', borderColor: 'var(--red)' } : undefined}
              >
                <FileText aria-hidden />
                <span className="desktop-only">{logPath ? text.logging : text.startLog}</span>
              </button>
              <select className="field" aria-label={text.export} value={format} onChange={(e) => setFormat(e.target.value as (typeof formats)[number])}>
                {formats.map((f) => <option key={f} value={f}>{f.toUpperCase()}</option>)}
              </select>
              <button type="button" className="btn primary" onClick={exportReport} aria-label={text.export} title={text.export}>
                <Download aria-hidden />
                <span className="desktop-only">{text.export}</span>
              </button>
              <button type="button" className="btn icon" onClick={() => setTheme(dark ? 'light' : 'dark')} aria-label={text.theme} title={text.theme}>
                {dark ? <Sun aria-hidden /> : <Moon aria-hidden />}
              </button>
              <button type="button" className="btn icon desktop-only" onClick={() => go('settings')} aria-label={text.settings} title={text.settings}>
                <Settings2 aria-hidden />
              </button>
            </div>
          </div>
        </header>

        <div className="content">
          {demo && (
            <div className="notice"><Info aria-hidden /> <span><strong style={{ color: 'var(--text)' }}>{t.common.demo}</strong></span></div>
          )}
          {error && <div className="notice" style={{ color: 'var(--red)', borderColor: 'var(--red)' }}><Info aria-hidden /> <span>{error}</span></div>}

          {page === 'overview' && (
            <Dashboard
              devices={devices}
              rows={rows}
              locale={locale}
              paused={paused}
              onNavigate={(p) => go(p)}
              onExport={exportReport}
            />
          )}
          {page === 'hardware' && <Hardware devices={devices} rows={rows} t={t} locale={locale} />}
          {page === 'sensors' && (
            <Sensors
              rows={rows}
              locale={locale}
              t={t}
              paused={paused}
              onReset={async (id) => {
                try {
                  await ResetStatistics(id)
                  if (!paused) await refresh()
                } catch (e) { pushToast(String(e), true) }
              }}
            />
          )}
          {page === 'diagnostics' && <Diagnostics t={t} locale={locale} />}
          {page === 'settings' && <Settings {...prefs} onExport={exportReport} />}
          {page === 'about' && <About t={t} />}
        </div>

        <footer className="footbar">
          <span><span className={`dot ${paused ? 'paused' : ''}`} /> {status}<span className="desktop-only">&nbsp; · &nbsp; {rows.length} {t.common.sensorsCount}</span></span>
          <span className="mono">{devices.length} {t.overview.devices.toLowerCase()} · {logPath ? text.logging : text.live}</span>
        </footer>
      </main>

      <CommandPalette
        open={paletteOpen}
        onClose={() => setPaletteOpen(false)}
        t={t}
        locale={locale}
        rows={rows}
        onPage={(p) => { setPaletteOpen(false); if ((pages as readonly string[]).includes(p)) go(p as Page) }}
        onSensor={(id) => {
          setPaletteOpen(false)
          go('sensors')
          window.dispatchEvent(new CustomEvent('kitsune:focus-sensor', { detail: id }))
        }}
        pageLabels={pages.reduce<Record<string, string>>((acc, p) => { acc[p] = t.nav[p]; return acc }, {})}
      />

      <div className="toast-host" role="status" aria-live="polite">
        {toasts.map((toast) => (
          <div key={toast.id} className={`toast ${toast.bad ? 'bad' : ''}`}>
            {toast.bad ? <X aria-hidden /> : <FileText aria-hidden />}
            <span>{toast.text}</span>
          </div>
        ))}
      </div>
    </div>
  )
}
