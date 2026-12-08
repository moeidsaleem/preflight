import { QueryClient } from '@tanstack/react-query'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const approve = vi.fn()
const reject = vi.fn()
vi.mock('@/api', async () => {
  class ApiError extends Error { status: number; constructor(status: number, m: string) { super(m); this.status = status } }
  return { api: { approve: (...a: unknown[]) => approve(...a), reject: (...a: unknown[]) => reject(...a) }, ApiError }
})

import { ApiError } from '@/api'
import { dequeue, enqueue, flushQueue, readQueue } from './offline'

const base = { kind: 'approve' as const, stepId: 's1', version: 3, label: 'PF-1', revisionHash: 'h' }

describe('offline and undo queue', () => {
  beforeEach(() => { localStorage.clear(); approve.mockReset(); reject.mockReset() })

  it('does not send a decision before its undo window closes', async () => {
    enqueue({ ...base, key: 'k1', sendAt: Date.now() + 5000 })
    await flushQueue(new QueryClient())
    expect(approve).not.toHaveBeenCalled()
    expect(readQueue()).toHaveLength(1)
  })

  it('undo removes the decision so nothing is ever sent', async () => {
    enqueue({ ...base, key: 'k1', sendAt: Date.now() + 5000 })
    dequeue('k1')
    await flushQueue(new QueryClient())
    expect(approve).not.toHaveBeenCalled()
    expect(readQueue()).toHaveLength(0)
  })

  it('replays with the original idempotency key and version, once', async () => {
    approve.mockResolvedValue({})
    enqueue({ ...base, key: 'k-original', sendAt: Date.now() - 1 })
    enqueue({ ...base, key: 'k-original', sendAt: Date.now() - 1 })
    const qc = new QueryClient()
    expect(await flushQueue(qc)).toBe(1)
    expect(await flushQueue(qc)).toBe(0)
    expect(approve).toHaveBeenCalledTimes(1)
    expect(approve).toHaveBeenCalledWith('s1', { revision_hash: 'h', confirm_hold: undefined }, { key: 'k-original', version: 3 })
    expect(readQueue()).toHaveLength(0)
  })

  it('keeps the decision when the network is still down and retries with the same key', async () => {
    approve.mockRejectedValueOnce(new TypeError('Failed to fetch'))
    enqueue({ ...base, key: 'k2', sendAt: Date.now() - 1 })
    await flushQueue(new QueryClient())
    expect(readQueue()).toHaveLength(1)
    approve.mockResolvedValueOnce({})
    await flushQueue(new QueryClient())
    expect(approve.mock.calls[1]?.[2]).toEqual({ key: 'k2', version: 3 })
    expect(readQueue()).toHaveLength(0)
  })

  it('drops a decision the server definitively refuses (stale version)', async () => {
    approve.mockRejectedValueOnce(new (ApiError as unknown as new (s: number, m: string) => Error)(412, 'stale'))
    enqueue({ ...base, key: 'k3', sendAt: Date.now() - 1 })
    await flushQueue(new QueryClient())
    expect(readQueue()).toHaveLength(0)
  })
})
