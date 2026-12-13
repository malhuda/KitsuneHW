import { useCallback, useEffect, useRef, useState } from 'react'
import { Snapshot } from '../../bindings/kitsunehw/desktopservice'
import type { SensorState } from '../../bindings/kitsunehw/internal/app/models'

const POLL_MS = 1000

// useSnapshot polls the typed Go binding. Collection always continues in Go;
// `paused` only freezes what the UI displays.
export function useSnapshot(paused: boolean) {
  const [rows, setRows] = useState<SensorState[]>([])
  const [error, setError] = useState<string | null>(null)
  const pausedRef = useRef(paused)
  pausedRef.current = paused

  const refresh = useCallback(async () => {
    try {
      const next = await Snapshot()
      setRows(next ?? [])
      setError(null)
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    }
  }, [])

  useEffect(() => {
    let alive = true
    let timer: ReturnType<typeof setTimeout>
    const tick = async () => {
      if (!pausedRef.current && alive) await refresh()
      if (alive) timer = setTimeout(tick, POLL_MS)
    }
    tick()
    return () => { alive = false; clearTimeout(timer) }
  }, [refresh])

  return { rows, error, refresh }
}
