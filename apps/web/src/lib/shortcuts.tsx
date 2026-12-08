import { useEffect, useRef } from 'react'

type Handler = (e: KeyboardEvent) => void
export type ShortcutMap = Record<string, Handler>

const typing = (t: EventTarget | null) => {
  const el = t as HTMLElement | null
  if (!el) return false
  return el.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName) || el.getAttribute('role') === 'combobox'
}

/** Single keys ('n', '?') and two-key sequences ('g i'). Ignored while typing or with modifiers. */
export function useShortcuts(map: ShortcutMap, enabled = true) {
  const ref = useRef(map)
  ref.current = map
  useEffect(() => {
    if (!enabled) return
    let prefix: string | null = null
    let timer: ReturnType<typeof setTimeout> | undefined
    const onKey = (e: KeyboardEvent) => {
      if (e.metaKey || e.ctrlKey || e.altKey || typing(e.target)) return
      const k = e.key.length === 1 ? e.key.toLowerCase() : e.key
      if (prefix) {
        const h = ref.current[`${prefix} ${k}`]
        prefix = null
        clearTimeout(timer)
        if (h) { e.preventDefault(); h(e) }
        return
      }
      if (Object.keys(ref.current).some((s) => s.startsWith(`${k} `))) {
        prefix = k
        timer = setTimeout(() => { prefix = null }, 900)
        return
      }
      const h = ref.current[k]
      if (h) { e.preventDefault(); h(e) }
    }
    window.addEventListener('keydown', onKey)
    return () => { window.removeEventListener('keydown', onKey); clearTimeout(timer) }
  }, [enabled])
}

export const SHORTCUT_HELP: [string, string][] = [
  ['⌘ K', 'Command palette'], ['N', 'New request'], ['G then H', 'Home'], ['G then I', 'Approvals inbox'], ['G then R', 'Requests'],
  ['G then D', 'Dashboard'], ['G then F', 'Finance'], ['J / K', 'Next / previous in a list'], ['A', 'Approve (on a request)'], ['R', 'Reject (reason required)'], ['?', 'This list'],
]
