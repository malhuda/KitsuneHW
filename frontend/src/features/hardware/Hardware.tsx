import { useEffect, useMemo, useRef, useState } from 'react'
import { ArrowUpRight, Cpu, HardDrive, MemoryStick, Monitor, Network, X } from 'lucide-react'
import type { Device } from '../../../bindings/kitsunehw/internal/domain/models'
import type { SensorState } from '../../../bindings/kitsunehw/internal/app/models'
import type { Locale, T } from '../../i18n'
import VendorLogo from '../../components/VendorLogo'
import { formatBytes, formatValue } from '../../lib/format'
import { sensorName } from '../../lib/sensorName'

interface Props {
  devices: Device[]
  rows: SensorState[]
  t: T
  locale: Locale
}

// Display order and localization for the card grid. Categories come from the Go
// collector, so anything unknown falls to the last section rather than vanish.
const previewLimit = 6
const collapseLabel = { en: 'Show fewer properties', id: 'Tampilkan lebih sedikit properti', ja: 'プロパティを折りたたむ' }
const order = ['cpu', 'motherboard', 'gpu', 'memory', 'storagePhysical', 'network', 'os', 'power']

const labels = {
  en: { cpu: 'Processor', motherboard: 'Motherboard / Chipset', gpu: 'Graphics adapter', memory: 'Memory', storagePhysical: 'Storage', storage: 'Storage', network: 'Network', os: 'Operating system', power: 'Power / Battery', other: 'Other', showAll: 'All properties', details: 'Details', noData: 'Not collected', docs: 'Readings' },
  id: { cpu: 'Prosesor', motherboard: 'Motherboard / Chipset', gpu: 'Adaptor grafis', memory: 'Memori', storagePhysical: 'Penyimpanan', storage: 'Penyimpanan', network: 'Jaringan', os: 'Sistem operasi', power: 'Daya / Baterai', other: 'Lainnya', showAll: 'Semua properti', details: 'Detail', noData: 'Tidak dikumpulkan', docs: 'Pembacaan' },
  ja: { cpu: 'プロセッサ', motherboard: 'マザーボード / チップセット', gpu: 'グラフィックス', memory: 'メモリ', storagePhysical: 'ストレージ', storage: 'ストレージ', network: 'ネットワーク', os: 'オペレーティングシステム', power: '電源 / バッテリー', other: 'その他', showAll: 'すべてのプロパティ', details: '詳細', noData: '未取得', docs: '計測値' },
} as const

// Friendlier names for raw collector property keys.
const propertyNames: Record<string, string> = {
  architecture: 'Architecture', identifier: 'Identifier', logicalProcessors: 'Logical processors',
  model: 'Model', ratedClockMHz: 'Rated clock', vendor: 'Vendor', baseboardManufacturer: 'Board vendor',
  baseboardProduct: 'Board model', baseboardVersion: 'Board revision', biosVendor: 'BIOS vendor',
  biosVersion: 'BIOS version', biosReleaseDate: 'BIOS date', systemFamily: 'System family',
  systemManufacturer: 'System vendor', systemProductName: 'System model', driverDate: 'Driver date',
  driverVersion: 'Driver version', pnpId: 'PnP ID', registryKey: 'Registry key', vramBytes: 'VRAM',
  filesystem: 'Filesystem', freeBytes: 'Free space', root: 'Mount', totalBytes: 'Capacity',
  availableBytes: 'Available', loadPercent: 'Load', bankLocator: 'Bank', configuredMTs: 'Configured speed',
  formFactor: 'Form factor', manufacturer: 'Manufacturer', partNumber: 'Part number', sizeBytes: 'Size',
  speedMTs: 'Speed', type: 'Type', description: 'Description', mtu: 'MTU', operStatus: 'Oper status',
  build: 'Build', currentBuild: 'Current build', displayVersion: 'Display version', productName: 'Product',
  version: 'Version', acOnline: 'AC online', batteryPresent: 'Battery present', chargePercent: 'Charge',
  busType: 'Bus', index: 'Index', product: 'Product', revision: 'Firmware', rotational: 'Rotational',
}

const pretty = (key: string) => propertyNames[key] ?? key.replace(/([A-Z])/g, ' $1').replace(/^./, (s) => s.toUpperCase())

export default function Hardware({ devices, rows, t, locale }: Props) {
  const l = labels[locale] ?? labels.en
  const [openId, setOpenId] = useState<string | null>(null)
  const [showAll, setShowAll] = useState(false)

  const groups = useMemo(() => {
    const rank = (d: Device) => {
      const i = order.indexOf(d.category)
      return i === -1 ? order.length : i
    }
    return [...devices].sort((a, b) => rank(a) - rank(b) || a.displayName.localeCompare(b.displayName))
  }, [devices])

  const open = groups.find((d) => d.id === openId) ?? null
  const sensors = useMemo(() => open ? rows.filter((r) => r.Sensor.deviceId === open.id) : [], [rows, open])

  const dialogRef = useRef<HTMLDialogElement>(null)
  const deviceId = open?.id
  useEffect(() => {
    const dialog = dialogRef.current
    if (!deviceId || !dialog) return
    dialog.showModal()
    return () => dialog.close()
  }, [deviceId])

  const iconFor = (category: string) => {
    if (category === 'cpu') return <Cpu aria-hidden />
    if (category === 'memory') return <MemoryStick aria-hidden />
    if (category === 'storagePhysical' || category === 'storage') return <HardDrive aria-hidden />
    if (category === 'network') return <Network aria-hidden />
    if (category === 'os') return <Monitor aria-hidden />
    return <Cpu aria-hidden />
  }

  const deviceLogo = (d: Device) => {
    if (d.category === 'motherboard') return <VendorLogo model={d.displayName} boardManufacturer={d.properties?.baseboardManufacturer ?? ''} />
    if (d.category === 'os') return <VendorLogo model={d.displayName} os />
    if (d.category === 'cpu' || d.category === 'gpu') return <VendorLogo model={d.displayName} />
    return iconFor(d.category)
  }

  const cardName = (category: string) => (l as Record<string, string>)[category] ?? l.other

  const subLine = (d: Device): string => {
    const p = d.properties ?? {}
    switch (d.category) {
      case 'cpu': return `${p.logicalProcessors ?? '—'} LP${p.ratedClockMHz ? ` · ${p.ratedClockMHz} MHz base` : ''}`
      case 'motherboard': return `${p.biosVendor ?? ''} ${p.biosVersion ?? ''}`.trim() || l.noData
      case 'gpu': return `${formatBytes(Number(p.vramBytes ?? 0))} · ${p.driverVersion ?? ''}`
      case 'memory': return p.partNumber
        ? `${formatBytes(Number(p.sizeBytes ?? 0))} · ${p.type ?? ''} ${p.speedMTs ?? ''} MT/s`
        : `${formatBytes(Number(p.totalBytes ?? 0))} · ${p.loadPercent ?? '—'}% used`
      case 'storagePhysical': return `${p.busType ?? ''} · ${p.revision ?? ''}`
      case 'storage': return `${formatBytes(Number(p.freeBytes ?? 0))} free of ${formatBytes(Number(p.totalBytes ?? 0))}`
      case 'os': return `${p.displayVersion ?? ''} · build ${p.build ?? ''}`
      case 'power': return p.chargePercent ? `${p.chargePercent}% · ${p.acOnline === 'true' ? 'AC' : 'battery'}` : l.noData
      default: return p.description ?? l.noData
    }
  }

  return (
    <div>
      <div className="pagehead">
        <div>
          <div className="label" style={{ marginBottom: 3 }}>{t.common.systemWorkspace}</div>
          <h1>{t.hardware.title}</h1>
          <p>{t.hardware.subtitle} · {devices.length} {t.overview.devices.toLowerCase()}</p>
        </div>
      </div>

      {devices.length === 0 && <div className="panel pad muted">{t.hardware.noDevices}</div>}

      {groups.some(d => Object.keys(d.properties ?? {}).length > previewLimit) && (
        <div className="row" style={{ marginBottom: 14 }}>
          <button type="button" className="btn" aria-controls="hardware-cards" aria-expanded={showAll} onClick={() => setShowAll(value => !value)}>
            {showAll ? collapseLabel[locale] : l.showAll}
          </button>
        </div>
      )}
      <div className="device-grid" id="hardware-cards">
        {groups.map((d) => {
          const keys = Object.keys(d.properties ?? {})
          const shown = showAll ? keys : keys.slice(0, previewLimit)
          return (
            <section className="panel device-card" key={d.id}>
              <div className="row">
                <span className="logo-tile">
                  {deviceLogo(d)}
                </span>
                <div className="grow">
                  <div className="label">{cardName(d.category)}</div>
                  <h2 style={{ marginTop: 3, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }} title={d.displayName}>{d.displayName}</h2>
                </div>
                <button type="button" className="btn icon ghost" aria-label={`${l.details}: ${d.displayName}`} onClick={() => setOpenId(d.id)}>
                  <ArrowUpRight aria-hidden />
                </button>
              </div>
              <dl>
                {shown.map((k) => (
                  <div key={k} style={{ display: 'contents' }}>
                    <dt>{pretty(k)}</dt>
                    <dd>{d.properties?.[k] ?? l.noData}</dd>
                  </div>
                ))}
                {keys.length === 0 && <><dt>{t.hardware.properties}</dt><dd>{l.noData}</dd></>}
              </dl>
              <div className="row between" style={{ marginTop: 12 }}>
                <small className="mono" style={{ overflow: 'hidden', textOverflow: 'ellipsis' }} title={d.id}>{d.id}</small>
                <small>{subLine(d)}</small>
              </div>
            </section>
          )
        })}
      </div>

      {open && (
          <dialog ref={dialogRef} className="hardware-dialog" aria-labelledby="hardware-detail-title"
            onCancel={(event) => { event.preventDefault(); setOpenId(null) }}
            onClick={(event) => {
              if (event.target !== event.currentTarget) return
              const box = event.currentTarget.getBoundingClientRect()
              if (event.clientX < box.left || event.clientX > box.right || event.clientY < box.top || event.clientY > box.bottom) setOpenId(null)
            }}>
            <div className="panel-head">
              <div className="row">
                <span className="logo-tile" style={{ width: 44, height: 38 }}>
                  {deviceLogo(open)}
                </span>
                <div>
                  <h2 id="hardware-detail-title">{open.displayName}</h2>
                  <p className="mono" style={{ fontSize: 10 }}>{open.id}</p>
                </div>
              </div>
              <button type="button" className="btn icon ghost" aria-label={t.common.close} onClick={() => setOpenId(null)}><X aria-hidden /></button>
            </div>
            <div className="modal-body">
              <dl className="stack" style={{ gap: 6, margin: 0 }}>
                {Object.keys(open.properties ?? {}).sort().map((k) => (
                  <div key={k} className="row between" style={{ gap: 14, alignItems: 'baseline' }}>
                    <dt className="muted" style={{ fontSize: 12 }}>{pretty(k)}</dt>
                    <dd className="mono" style={{ margin: 0, fontSize: 12, textAlign: 'right', overflowWrap: 'anywhere' }}>{open.properties?.[k]}</dd>
                  </div>
                ))}
                {Object.keys(open.properties ?? {}).length === 0 && <p className="muted">{l.noData}</p>}
              </dl>
              <h3 style={{ marginTop: 6 }}>{l.docs}</h3>
              {sensors.length > 0 ? (
                <div className="table-wrap">
                  <table>
                    <thead><tr><th>{t.sensors.name}</th><th className="num">{t.sensors.current}</th><th>{t.sensors.status}</th></tr></thead>
                    <tbody>
                      {sensors.map((r) => (
                        <tr key={r.Sensor.id}>
                          <td>{sensorName(r.Sensor, locale)}</td>
                          <td className={`num ${r.Latest.status === 'ok' ? 'accent' : ''}`}>{formatValue(r.Latest.value, r.Sensor.unit)}</td>
                          <td><span className={`status-cell ${r.Latest.status === 'ok' ? 'ok' : 'warn'}`}>{t.statuses[r.Latest.status as keyof T['statuses']] ?? t.statuses.unknown}</span></td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              ) : <p className="muted" style={{ fontSize: 12 }}>{t.common.noData}</p>}
            </div>
          </dialog>
      )}
    </div>
  )
}
