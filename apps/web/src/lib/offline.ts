import { api, ApiError } from '@/api'
import type { QueryClient } from '@tanstack/react-query'
import { toast } from '@/components/ui/toast'

export type QueuedAction =
  | { kind: 'approve'; stepId: string; key: string; version: number; revisionHash?: string; label: string; confirmHold?: boolean; sendAt: number }
  | { kind: 'reject'; stepId: string; key: string; version: number; reason: string; label: string; sendAt: number }

const STORE = 'pf-offline-queue'
const subs = new Set<() => void>()

export function readQueue(): QueuedAction[] {
  try { return JSON.parse(localStorage.getItem(STORE) ?? '[]') as QueuedAction[] } catch { return [] }
}
function write(q: QueuedAction[]) {
  try { localStorage.setItem(STORE, JSON.stringify(q)) } catch { /* ignore */ }
  subs.forEach((f) => f())
}
export const subscribeQueue = (f: () => void) => { subs.add(f); return () => { subs.delete(f) } }
export function dequeue(key: string) {
  write(readQueue().filter((x) => x.key !== key))
}
export const pendingKeys = () => new Set(readQueue().map((q) => q.stepId))
export function enqueue(a: QueuedAction) {
  const q = readQueue()
  if (q.some((x) => x.key === a.key)) return
  write([...q, a])
}

export function isNetworkError(e: unknown): boolean {
  return !(e instanceof ApiError) && (e instanceof TypeError || !navigator.onLine)
}

let flushing = false
/** Replays queued approvals in order with their original idempotency keys. Safe to call repeatedly. */
export async function flushQueue(qc: QueryClient): Promise<number> {
  if (flushing) return 0
  flushing = true
  let sent = 0
  try {
    for (const a of readQueue()) {
      if (a.sendAt > Date.now()) continue
      try {
        if (a.kind === 'approve') await api.approve(a.stepId, { revision_hash: a.revisionHash, confirm_hold: a.confirmHold }, { key: a.key, version: a.version })
        else await api.reject(a.stepId, { reason: a.reason }, { key: a.key, version: a.version })
        sent++
      } catch (e) {
        if (isNetworkError(e)) break
        // A definite server answer (stale, forbidden, already decided): drop it and say so; the refresh shows the truth.
        if (e instanceof ApiError) toast({ kind: 'error', title: `${a.label} was not recorded`, body: e.type === 'stale_revision' ? 'It changed after you opened it. Review the new version and decide again.' : e.detail, duration: 8000 })
      }
      write(readQueue().filter((x) => x.key !== a.key))
    }
  } finally {
    flushing = false
  }
  if (sent) await qc.invalidateQueries()
  return sent
}
