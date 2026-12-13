// Browser storage bridge for alert thresholds. Settings writes, Dashboard
// listens: same-window changes arrive as a custom event, other windows as a
// storage event. Kept out of alerts.ts so the Node self-check stays React-free.
import { useCallback, useEffect, useState } from 'react'
import {
  DEFAULT_THRESHOLDS, THRESHOLDS_KEY, normalizeThresholds, parseThresholds, serializeThresholds,
  type AlertThresholds,
} from './alerts'

const SYNC_EVENT = 'kitsune:alerts'

function read(): AlertThresholds {
  if (typeof window === 'undefined') return { ...DEFAULT_THRESHOLDS }
  return parseThresholds(window.localStorage.getItem(THRESHOLDS_KEY))
}

/** Persist merged, clamped thresholds and notify every mounted view. */
export function saveThresholds(patch: Partial<AlertThresholds>): AlertThresholds {
  const next = normalizeThresholds({ ...read(), ...patch })
  if (typeof window !== 'undefined') {
    window.localStorage.setItem(THRESHOLDS_KEY, serializeThresholds(next))
    window.dispatchEvent(new Event(SYNC_EVENT))
  }
  return next
}

export function useAlertThresholds(): [AlertThresholds, (patch: Partial<AlertThresholds>) => void] {
  const [value, setValue] = useState(read)

  useEffect(() => {
    const sync = () => setValue(read())
    const onStorage = (e: StorageEvent) => { if (e.key === THRESHOLDS_KEY) sync() }
    window.addEventListener(SYNC_EVENT, sync)
    window.addEventListener('storage', onStorage)
    return () => {
      window.removeEventListener(SYNC_EVENT, sync)
      window.removeEventListener('storage', onStorage)
    }
  }, [])

  const update = useCallback((patch: Partial<AlertThresholds>) => setValue(saveThresholds(patch)), [])
  return [value, update]
}
