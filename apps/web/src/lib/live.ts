import type { QueryClient } from '@tanstack/react-query'
import { MOCK } from '@/api'

/** Server-sent events: data carries ids only, so the client just invalidates affected queries. */
export function startLive(qc: QueryClient): () => void {
  if (MOCK || typeof EventSource === 'undefined') return () => {}
  let es: EventSource | null = null
  let stopped = false
  let retry = 1000
  const refresh = () => {
    for (const k of ['requests', 'request', 'approvals', 'me', 'brief', 'dashboard', 'finance', 'notifications']) void qc.invalidateQueries({ queryKey: [k] })
  }
  const open = () => {
    if (stopped) return
    es = new EventSource('/api/v1/events/stream', { withCredentials: true })
    es.onopen = () => { retry = 1000 }
    for (const ev of ['request.changed', 'approval.assigned', 'notification.created']) es.addEventListener(ev, refresh)
    es.onerror = () => {
      es?.close()
      if (!stopped) setTimeout(open, Math.min(retry *= 2, 30_000))
    }
  }
  open()
  return () => { stopped = true; es?.close() }
}
