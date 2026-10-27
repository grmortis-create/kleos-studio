import { useCallback, useEffect, useRef, useState } from 'react'

export type Theme = 'dark' | 'light'

export function useTheme(): [Theme, (t: Theme) => void] {
  const [theme, setTheme] = useState<Theme>(() => (document.documentElement.dataset.theme as Theme) || 'dark')
  const set = useCallback((t: Theme) => {
    document.documentElement.dataset.theme = t
    try {
      localStorage.setItem('kleos-theme', t)
    } catch {
      /* ignore */
    }
    setTheme(t)
  }, [])
  return [theme, set]
}

/** Debounced value. */
export function useDebounced<T>(value: T, delay = 250): T {
  const [v, setV] = useState(value)
  useEffect(() => {
    const t = setTimeout(() => setV(value), delay)
    return () => clearTimeout(t)
  }, [value, delay])
  return v
}

/** Persist a piece of UI state in localStorage. */
export function useLocalState<T>(key: string, initial: T): [T, (v: T | ((p: T) => T)) => void] {
  const [v, setV] = useState<T>(() => {
    try {
      const raw = localStorage.getItem(`kleos:${key}`)
      return raw ? (JSON.parse(raw) as T) : initial
    } catch {
      return initial
    }
  })
  const set = useCallback(
    (nv: T | ((p: T) => T)) => {
      setV((prev) => {
        const next = typeof nv === 'function' ? (nv as (p: T) => T)(prev) : nv
        try {
          localStorage.setItem(`kleos:${key}`, JSON.stringify(next))
        } catch {
          /* ignore */
        }
        return next
      })
    },
    [key],
  )
  return [v, set]
}

/** Copy text to the clipboard; returns [copied, copy]. */
export function useCopy(timeout = 1600): [boolean, (text: string) => Promise<void>] {
  const [copied, setCopied] = useState(false)
  const t = useRef<ReturnType<typeof setTimeout>>(undefined)
  const copy = useCallback(
    async (text: string) => {
      try {
        await navigator.clipboard.writeText(text)
      } catch {
        const ta = document.createElement('textarea')
        ta.value = text
        document.body.appendChild(ta)
        ta.select()
        document.execCommand('copy')
        ta.remove()
      }
      setCopied(true)
      clearTimeout(t.current)
      t.current = setTimeout(() => setCopied(false), timeout)
    },
    [timeout],
  )
  return [copied, copy]
}

/** Global keyboard shortcut (e.g. "mod+k"). */
export function useHotkey(combo: string, handler: (e: KeyboardEvent) => void) {
  const ref = useRef(handler)
  ref.current = handler
  useEffect(() => {
    const parts = combo.toLowerCase().split('+')
    const key = parts[parts.length - 1]
    const mod = parts.includes('mod')
    const shift = parts.includes('shift')
    const on = (e: KeyboardEvent) => {
      if (e.key.toLowerCase() !== key) return
      if (mod !== (e.metaKey || e.ctrlKey)) return
      if (shift !== e.shiftKey) return
      ref.current(e)
    }
    window.addEventListener('keydown', on)
    return () => window.removeEventListener('keydown', on)
  }, [combo])
}
