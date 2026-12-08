import { api, ApiError } from '@/api'
import type { QueryClient } from '@tanstack/react-query'
import { toast } from '@/components/ui/toast'
import { newKey } from '@/lib/idempotency'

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

const isStale = (e: unknown) => e instanceof ApiError && e.status === 412

async function send(a: QueuedAction, version = a.version, key = a.key) {
  if (a.kind === 'approve') await api.approve(a.stepId, { revision_hash: a.revisionHash, confirm_hold: a.confirmHold }, { key, version })
  else await api.reject(a.stepId, { reason: a.reason }, { key, version })
}

/**
 * The request version also moves for harmless reasons (a read receipt, a comment). A 412 is only final when
 * the approver would now be deciding on different content: the revision hash they saw must still be current.
 */
async function retryIfSameContent(a: QueuedAction): Promise<boolean> {
  const card = await api.approval(a.stepId)
  if (a.kind === 'approve' && a.revisionHash && card.request.revision.content_hash !== a.revisionHash) return false
  if (card.step.status !== 'pending') return false
  await send(a, card.request.version, newKey())
  return true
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
        await send(a)
        sent++
      } catch (first) {
        if (isNetworkError(first)) break
        let err: unknown = first
        if (isStale(first)) {
          try {
            if (await retryIfSameContent(a)) { sent++; write(readQueue().filter((x) => x.key !== a.key)); continue }
          } catch (second) { err = second }
        }
        if (isNetworkError(err)) break
        // A definite server answer (stale content, forbidden, already decided): drop it and say so; the refresh shows the truth.
        if (err instanceof ApiError) toast({ kind: 'error', title: `${a.label} was not recorded`, body: err.type.startsWith('stale') ? 'It changed after you opened it. Review the new version and decide again.' : err.detail, duration: 8000 })
      }
      write(readQueue().filter((x) => x.key !== a.key))
    }
  } finally {
    flushing = false
  }
  if (sent) await qc.invalidateQueries()
  return sent
}
