import { useEffect, useMemo, useState } from 'react'
import {
  AlertTriangle, BatteryCharging, Bolt, Download, Gauge, HardDrive, MemoryStick, Network,
  ShieldCheck, Thermometer,
} from 'lucide-react'
import type { SensorState } from '../../bindings/kitsunehw/internal/app/models'
import type { Device } from '../../bindings/kitsunehw/internal/domain/models'
import type { Locale } from '../i18n'
import VendorLogo from '../components/VendorLogo'
import { evaluateAlerts } from '../lib/alerts'
import { useAlertThresholds } from '../lib/alertsStore'
import { formatBytes, formatValue } from '../lib/format'
import { sensorName } from '../lib/sensorName'
import { appendSample, deriveSeries, toMillis, type ChartSeries, type Sample } from './dashboardChart'
import './Dashboard.css'

interface Props {
  rows: SensorState[]
  devices: Device[]
  locale: Locale
  paused: boolean
  onNavigate: (page: 'sensors') => void
  onExport: () => void
}

const copy = {
  en: {
    eyebrow: 'System workspace', title: 'System overview',
    subtitle: 'A complete view of your system, from silicon to sensors.',
    all: 'All sensors', exportLabel: 'Export report',
    charts: 'Activity', chartsSub: 'Processor, memory and disk trend', cpu: 'CPU', ram: 'RAM', disk: 'Disk',
    live: 'LIVE', frozen: 'PAUSED', noData: 'NO READINGS', samples: 'samples', min: 'min', max: 'max', avg: 'avg',
    gapNote: 'Zero is a real reading. A break means no valid sample.',
    snapshot: 'Sensor snapshot', snapshotHint: 'Key readings · current session',
    health: 'System health', healthHint: 'Live status from this machine',
    cpuLoad: 'CPU load', memUsed: 'Memory used', diskFree: 'Disk free', battery: 'Battery', clock: 'CPU clock',
    uptime: 'Uptime', vsRated: 'of rated base clock', ofInstalled: 'of installed memory',
    charging: 'charging', remaining: 'remaining', onBattery: 'on battery',
    current: 'Current', device: 'Device', status: 'Status', notAvailable: '—',
    noDevice: 'Not available', privacy: 'Missing data stays missing. KitsuneHW never invents sensor values.',
    processor: 'Processor', motherboard: 'Motherboard', graphics: 'Graphics', os: 'Operating system',
  },
  id: {
    eyebrow: 'Ruang kerja sistem', title: 'Ringkasan sistem',
    subtitle: 'Pandangan lengkap sistem, dari silikon hingga sensor.',
    all: 'Semua sensor', exportLabel: 'Ekspor laporan',
    charts: 'Aktivitas', chartsSub: 'Tren prosesor, memori dan disk', cpu: 'CPU', ram: 'RAM', disk: 'Disk',
    live: 'LANGSUNG', frozen: 'DIJEDA', noData: 'TANPA DATA', samples: 'sampel', min: 'min', max: 'maks', avg: 'rata',
    gapNote: 'Nol adalah nilai nyata. Garis putus berarti tidak ada sampel valid.',
    snapshot: 'Cuplikan sensor', snapshotHint: 'Pembacaan utama · sesi saat ini',
    health: 'Kesehatan sistem', healthHint: 'Status langsung dari mesin ini',
    cpuLoad: 'Beban CPU', memUsed: 'Memori terpakai', diskFree: 'Ruang disk', battery: 'Baterai', clock: 'Clock CPU',
    uptime: 'Uptime', vsRated: 'dari clock dasar', ofInstalled: 'dari memori terpasang',
    charging: 'mengisi', remaining: 'tersisa', onBattery: 'pakai baterai',
    current: 'Saat ini', device: 'Perangkat', status: 'Status', notAvailable: '—',
    noDevice: 'Tidak tersedia', privacy: 'Data yang hilang tetap hilang. KitsuneHW tidak pernah mengarang nilai sensor.',
    processor: 'Prosesor', motherboard: 'Motherboard', graphics: 'Grafis', os: 'Sistem operasi',
  },
  ja: {
    eyebrow: 'システムワークスペース', title: 'システム概要',
    subtitle: 'シリコンからセンサーまで、システム全体を表示します。',
    all: 'すべてのセンサー', exportLabel: 'レポート出力',
    charts: 'アクティビティ', chartsSub: 'プロセッサ、メモリ、ディスクの推移', cpu: 'CPU', ram: 'RAM', disk: 'ディスク',
    live: 'ライブ', frozen: '一時停止', noData: 'データなし', samples: 'サンプル', min: '最小', max: '最大', avg: '平均',
    gapNote: '0 は実測値です。線の途切れは有効なサンプルがない箇所です。',
    snapshot: 'センサー・スナップショット', snapshotHint: '主要な計測値 · 現在のセッション',
    health: 'システム状態', healthHint: 'このマシンの実測ステータス',
    cpuLoad: 'CPU 負荷', memUsed: 'メモリ使用率', diskFree: '空き容量', battery: 'バッテリー', clock: 'CPU クロック',
    uptime: '稼働時間', vsRated: '基本クロック比', ofInstalled: '搭載メモリに対して',
    charging: '充電中', remaining: '残り', onBattery: 'バッテリー駆動',
    current: '現在', device: 'デバイス', status: '状態', notAvailable: '—',
    noDevice: '利用できません', privacy: '取得できないデータは欠測のままです。KitsuneHW はセンサー値を捏造しません。',
    processor: 'プロセッサ', motherboard: 'マザーボード', graphics: 'グラフィックス', os: 'オペレーティングシステム',
  },
} 

type Copy = Record<keyof typeof copy['en'], string>

const val = (row: SensorState | undefined) => {
  const v = row?.Latest.value
  return row && row.Latest.status === 'ok' && typeof v === 'number' ? v : null
}
const pct = (n: number | null, digits = 0) => (n === null ? '—' : `${n.toFixed(digits)}%`)

function sampleOf(row: SensorState | undefined): Sample | null {
  if (!row) return null
  const at = toMillis(row.Latest.timestamp)
  if (!Number.isFinite(at)) return null
  return { at, value: val(row), seq: row.Latest.sequence }
}

function append(history: Sample[], row: SensorState | undefined): Sample[] {
  const sample = sampleOf(row)
  return sample ? appendSample(history, sample) : history
}

/** One percent-scale chart with up to three series, sharing a time axis. */
function Trend({ series, c, labels, colors }: {
  series: ChartSeries[]; c: Copy; labels: string[]; colors: string[]
}) {
  const to = Math.max(0, ...series.map((s) => s.to))
  const from = to ? Math.min(...series.map((s) => (s.to ? s.from : to))) : 0
  const span = to - from || 1
  const x = (at: number) => 42 + ((at - from) / span) * 598
  const y = (v: number) => 143 - (Math.min(100, Math.max(0, v)) / 100) * 125
  const ticks = [0, 25, 50, 75, 100]
  const count = series.reduce((n, s) => n + s.stats.count, 0)
  const gaps = series.reduce((n, s) => n + s.gapCount, 0)

  return (
    <div className="trend">
      <div className="chart-legend">
        {labels.map((label, i) => (
          <span key={label}>
            <i className="swatch" style={{ background: colors[i] }} />
            {label} <b>{pct(series[i]?.stats.latest ?? null)}</b>
          </span>
        ))}
      </div>
      <svg className="chart-svg" viewBox="0 0 650 174" preserveAspectRatio="none" role="img" aria-label={`${c.charts}: ${labels.map((l, i) => `${l} ${pct(series[i]?.stats.latest ?? null)}`).join(', ')}`}>
        {ticks.map((v) => (
          <g key={v}>
            <line x1="42" x2="640" y1={y(v)} y2={y(v)} />
            <text x="1" y={y(v) + 3}>{v}%</text>
          </g>
        ))}
        {[0, 1, 2, 3, 4].map((i) => (
          <text key={i} x={42 + i * 149.5} y="164" textAnchor={i === 0 ? 'start' : i === 4 ? 'end' : 'middle'}>
            {i === 4 ? 'now' : `−${Math.round((span / 1000) * (1 - i / 4))}s`}
          </text>
        ))}
        {series.map((s, i) => (
          <g key={labels[i]}>
            {s.segments.map((points, j) => (
              <polyline
                key={j}
                points={points.map((p) => `${x(from + (p.x / 100) * span).toFixed(1)},${y(100 - p.y).toFixed(1)}`).join(' ')}
                fill="none"
                stroke={colors[i]}
                strokeWidth="2"
                strokeLinecap="round"
                strokeLinejoin="round"
                vectorEffect="non-scaling-stroke"
              />
            ))}
          </g>
        ))}
      </svg>
      <div className="trend-foot">
        <span>{count} {c.samples}</span>
        {gaps > 0 && <span className="amber">{gaps} ×</span>}
        <span>{c.gapNote}</span>
      </div>
    </div>
  )
}

function Stat({ label, value, unit, foot, width, icon }: {
  label: string; value: string; unit?: string; foot: string; width: number | null; icon: React.ReactNode
}) {
  return (
    <div className="panel stat">
      <div className="stat-top"><span>{label}</span><span className="stat-icon">{icon}</span></div>
      <div className="stat-value tabular">{value}{unit && <span> {unit}</span>}</div>
      <div className="stat-foot">{foot}</div>
      <div className="meter"><b style={{ width: `${Math.min(100, Math.max(0, width ?? 0))}%` }} /></div>
    </div>
  )
}

export default function Dashboard({ rows, devices, locale, paused, onNavigate, onExport }: Props) {
  const c = copy[locale] ?? copy.en
  const [history, setHistory] = useState<{ cpu: Sample[]; mem: Sample[]; disk: Sample[] }>({ cpu: [], mem: [], disk: [] })
  const [now, setNow] = useState(() => Date.now())
  const [thresholds] = useAlertThresholds()

  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(timer)
  }, [])

  const find = (suffix: string) => rows.find((r) => r.Sensor.id.endsWith(suffix))

  useEffect(() => {
    setHistory((prev) => {
      const next = {
        cpu: append(prev.cpu, find('/load.total')),
        mem: append(prev.mem, find('/used.percent')),
        disk: append(prev.disk, find('/free.percent')),
      }
      return next.cpu === prev.cpu && next.mem === prev.mem && next.disk === prev.disk ? prev : next
    })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [rows])

  const series = useMemo(() => ({
    cpu: deriveSeries(history.cpu),
    mem: deriveSeries(history.mem),
    disk: deriveSeries(history.disk),
  }), [history])

  const alerts = useMemo(() => evaluateAlerts(rows, locale, thresholds), [rows, locale, thresholds])
  // Charts must age from the newest trend sample, not from unrelated row updates.
  const newest = Math.max(series.cpu.to, series.mem.to, series.disk.to)
  const frozen = newest > 0 && now - newest > 3000

  const cpu = devices.find((d) => d.category === 'cpu')
  const board = devices.find((d) => d.category === 'motherboard')
  const gpu = devices.find((d) => d.category === 'gpu')
  const os = devices.find((d) => d.category === 'os')
  const dimms = devices.filter((d) => d.category === 'memory' && d.properties?.partNumber)
  const physical = devices.find((d) => d.category === 'memory' && !d.properties?.partNumber)
  const freeRow = find('/free.percent')
  const storage = devices.find((d) => d.id === freeRow?.Sensor.deviceId)

  const cpuLoad = val(find('/load.total'))
  const memUsed = val(find('/used.percent'))
  const freeBytes = val(rows.find(r => r.Sensor.deviceId === freeRow?.Sensor.deviceId && r.Sensor.id.endsWith('/free.bytes')))
  const charge = val(find('/charge.percent'))
  const acOnline = val(find('/ac.online'))
  const runtime = val(find('/runtime.seconds'))
  const clock = val(find('/clock.max'))
  const ratedMhz = Number(cpu?.properties?.ratedClockMHz ?? 0)
  const totalMem = Number(physical?.properties?.totalBytes ?? 0)
  const freePct = val(freeRow)
  const netRow = rows.filter((r) => r.Sensor.id.endsWith('/rx.bytes_per_sec')).sort((a, b) => (b.Latest.value ?? 0) - (a.Latest.value ?? 0))[0]

  const picked = [
    find('/load.total'), find('/used.percent'), find('/free.bytes'),
    find('/clock.max') ?? find('/clock.core0'), find('/charge.percent'), find('/uptime.seconds'),
  ].filter(Boolean) as SensorState[]

  const strip = (key: string, category: string, name: string, sub: string) => (
    <div className="summary-item" key={key}>
      <span className="logo-tile"><VendorLogo model={name} os={key === 'os'} boardManufacturer={key === 'board' ? board?.properties?.baseboardManufacturer ?? '' : undefined} /></span>
      <div className="grow">
        <small>{category}</small>
        <strong title={name}>{name}</strong>
        <small>{sub}</small>
      </div>
    </div>
  )

  return (
    <div className="dash-root">
      <div className="pagehead">
        <div>
          <div className="label" style={{ marginBottom: 3 }}>{c.eyebrow}</div>
          <h1>{c.title}</h1>
          <p>{c.subtitle}</p>
        </div>
        <div className="row wrap">
          <button type="button" className="btn" onClick={() => onNavigate('sensors')}>{c.all}</button>
          <button type="button" className="btn primary" onClick={onExport}>
            <Download aria-hidden /> {c.exportLabel}
          </button>
        </div>
      </div>

      <div className="panel summary">
        {strip('cpu', c.processor, cpu?.displayName || c.noDevice, cpu ? `${cpu.properties?.logicalProcessors ?? '—'} LP${ratedMhz ? ` · ${ratedMhz} MHz` : ''}` : '')}
        {strip('board', c.motherboard, board?.displayName || c.noDevice, board ? `${board.properties?.biosVersion ?? ''}`.trim() : '')}
        {strip('gpu', c.graphics, gpu?.displayName || c.noDevice, gpu ? `${formatBytes(Number(gpu.properties?.vramBytes ?? 0))} · ${gpu.properties?.driverVersion ?? ''}` : '')}
        {strip('os', c.os, os?.displayName || c.noDevice, os ? `${os.properties?.displayVersion ?? ''} · ${os.properties?.architecture ?? ''}` : '')}
      </div>

      <div className="stats">
        <Stat label={c.cpuLoad} value={pct(cpuLoad)} foot={cpuLoad === null ? c.noData : `${series.cpu.stats.count} ${c.samples}`} width={cpuLoad} icon={<Gauge />} />
        <Stat label={c.memUsed} value={pct(memUsed)} foot={totalMem ? `${formatBytes(totalMem)} ${c.ofInstalled}` : c.noData} width={memUsed} icon={<MemoryStick />} />
        <Stat label={c.diskFree} value={pct(freePct)} foot={freeBytes !== null ? formatBytes(freeBytes) : c.noData} width={freePct} icon={<HardDrive />} />
        {charge !== null
          ? <Stat label={c.battery} value={pct(charge)} foot={acOnline === 1 ? c.charging : runtime !== null ? `${formatDuration(runtime)} ${c.remaining}` : c.onBattery} width={charge} icon={<BatteryCharging />} />
          : <Stat label={c.clock} value={clock === null ? '—' : String(Math.round(clock))} unit="MHz" foot={ratedMhz && clock !== null ? `${Math.round((clock / ratedMhz) * 100)}% ${c.vsRated}` : c.noData} width={ratedMhz && clock !== null ? (clock / ratedMhz) * 100 : null} icon={<Bolt />} />}
      </div>

      {alerts.length > 0 && (
        <div className="dash-alerts" aria-live="polite">
          {alerts.map((a) => (
            <div key={a.id} className={`dash-alert ${a.severity}`}><AlertTriangle aria-hidden /><span>{a.text}</span></div>
          ))}
        </div>
      )}

      <div className="overview-grid">
        <section className="panel">
          <div className="panel-head">
            <div><h2>{c.charts}</h2><p>{c.chartsSub}</p></div>
            <span className={`tag ${paused || frozen ? '' : 'green'}`}>
              <span className={`dot ${paused || frozen ? 'paused' : ''}`} /> {paused || frozen ? c.frozen : c.live}
            </span>
          </div>
          <div className="chart-body">
            <Trend
              series={[series.cpu, series.mem, series.disk]}
              c={c}
              labels={[c.cpu, c.ram, c.disk]}
              colors={['var(--dash-cpu)', 'var(--dash-ram)', 'var(--dash-disk)']}
            />
          </div>
        </section>

        <section className="panel">
          <div className="panel-head">
            <div><h2>{c.health}</h2><p>{c.healthHint}</p></div>
            <span className="tag">{rows.length}</span>
          </div>
          <div className="status-list">
            <div className="status-line">
              <Gauge aria-hidden />
              <div><strong>{c.cpuLoad}</strong><small>{cpu?.displayName || c.noDevice}</small></div>
              <div className={`right mono ${cpuLoad !== null ? 'green' : 'pending'}`}>{pct(cpuLoad, 1)}</div>
            </div>
            <div className="status-line">
              <MemoryStick aria-hidden />
              <div><strong>{c.memUsed}</strong><small>{dimms.length} DIMM · {dimms[0]?.properties?.speedMTs ?? '—'} MT/s</small></div>
              <div className={`right mono ${memUsed !== null ? 'green' : 'pending'}`}>{pct(memUsed, 1)}</div>
            </div>
            <div className="status-line">
              <HardDrive aria-hidden />
              <div><strong>{c.diskFree}</strong><small>{storage?.displayName || c.noDevice}</small></div>
              <div className={`right mono ${freeBytes !== null ? 'green' : 'pending'}`}>{freeBytes !== null ? formatBytes(freeBytes) : '—'}</div>
            </div>
            <div className="status-line">
              <Thermometer aria-hidden />
              <div><strong>{c.clock}</strong><small>{ratedMhz ? `${ratedMhz} MHz base` : c.noDevice}</small></div>
              <div className={`right mono ${clock !== null ? 'green' : 'pending'}`}>{clock !== null ? `${Math.round(clock)} MHz` : '—'}</div>
            </div>
            {netRow && (
              <div className="status-line">
                <Network aria-hidden />
                <div><strong>{c.device}</strong><small>{netRow.Sensor.name}</small></div>
                <div className="right mono green">{formatValue(netRow.Latest.value, 'B/s')}</div>
              </div>
            )}
          </div>
        </section>
      </div>

      <section className="panel">
        <div className="panel-head">
          <div><h2>{c.snapshot}</h2><p>{c.snapshotHint}</p></div>
          <button type="button" className="btn" onClick={() => onNavigate('sensors')}>{c.all}</button>
        </div>
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th scope="col">{c.snapshot}</th>
                <th scope="col">{c.device}</th>
                <th scope="col" className="num">{c.current}</th>
                <th scope="col" className="num">{c.min}</th>
                <th scope="col" className="num">{c.max}</th>
                <th scope="col" className="num">{c.avg}</th>
                <th scope="col">{c.status}</th>
              </tr>
            </thead>
            <tbody>
              {picked.map((r) => {
                const status = r.Latest.status || 'unavailable'
                return (
                  <tr key={r.Sensor.id}>
                    <td><button type="button" className="sensor-name" onClick={() => onNavigate('sensors')}>{sensorName(r.Sensor, locale)}</button></td>
                    <td className="muted">{r.Sensor.deviceId}</td>
                    <td className={`num ${status === 'ok' ? 'accent' : ''}`}>{formatValue(r.Latest.value, r.Sensor.unit)}</td>
                    <td className="num muted">{r.Stats.count ? formatValue(r.Stats.min, r.Sensor.unit) : '—'}</td>
                    <td className="num muted">{r.Stats.count ? formatValue(r.Stats.max, r.Sensor.unit) : '—'}</td>
                    <td className="num muted">{r.Stats.count ? formatValue(r.Stats.sum / r.Stats.count, r.Sensor.unit) : '—'}</td>
                    <td>
                      <span className={`status-cell ${status === 'ok' ? 'ok' : status === 'unavailable' || status === 'stale' ? 'warn' : 'bad'}`}>
                        <span className="dot" style={{ background: 'currentColor' }} /> {status}
                      </span>
                    </td>
                  </tr>
                )
              })}
              {picked.length === 0 && <tr><td colSpan={7} className="empty">{c.noData}</td></tr>}
            </tbody>
          </table>
        </div>
      </section>

      <div className="dash-privacy"><ShieldCheck aria-hidden /> {c.privacy}</div>
    </div>
  )
}

function formatDuration(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds))
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  return h > 0 ? `${h}h ${m}m` : `${m}m`
}
