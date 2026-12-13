// Tiny event-backed toasts so any page can report a result without prop drilling.
import { useEffect, useState } from 'react'

export type Toast = { id: number; text: string; bad?: boolean }

const EVENT = 'kitsune:toast'
let seq = 0

export function pushToast(text: string, bad = false) {
  window.dispatchEvent(new CustomEvent(EVENT, { detail: { id: ++seq, text, bad } }))
}

export function useToasts(ttlMs = 4000): Toast[] {
  const [items, setItems] = useState<Toast[]>([])
  useEffect(() => {
    const onToast = (e: Event) => {
      const toast = (e as CustomEvent<Toast>).detail
      setItems((prev) => [...prev.slice(-3), toast])
      setTimeout(() => setItems((prev) => prev.filter((x) => x.id !== toast.id)), ttlMs)
    }
    window.addEventListener(EVENT, onToast)
    return () => window.removeEventListener(EVENT, onToast)
  }, [ttlMs])
  return items
}
