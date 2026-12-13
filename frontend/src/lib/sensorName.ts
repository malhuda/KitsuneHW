import type { Sensor } from '../../bindings/kitsunehw/internal/domain/models'
import type { Locale } from '../i18n'

// Translate metric semantics; keep device names and exported sensor IDs intact.
export function sensorName(s: Sensor, locale: Locale): string {
  if (locale === 'en') return s.name
  const jp = locale === 'ja'
  if (s.id.endsWith('/load.total')) return jp ? 'CPU 使用率（全体）' : 'Beban CPU total'
  if (s.id.includes('/load.core')) return jp ? `論理 CPU ${s.channel?.slice(4)} 使用率` : `Beban CPU logis ${s.channel?.slice(4)}`
  if (s.id.includes(':mem:') && s.metricKey === 'used') return jp ? 'メモリ使用率' : 'Memori terpakai'
  if (s.metricKey === 'available' && s.unit === 'B') return jp ? '利用可能メモリ' : 'Memori tersedia'
  if (s.metricKey === 'uptime') return jp ? '稼働時間' : 'Waktu aktif'
  if (s.metricKey === 'free' && s.id.includes(':disk:')) return `${jp ? '空き容量' : 'Ruang kosong'} · ${s.deviceId.split(':').slice(2).join(':')}`
  return s.name
}
