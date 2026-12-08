import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { useRef } from 'react'
import { api, ApiError } from '@/api'
import { newKey } from '@/lib/idempotency'
import type * as T from './types'

export const qk = {
  me: ['me'] as const,
  requests: (f?: object) => ['requests', f ?? {}] as const,
  request: (id: string) => ['request', id] as const,
  approvals: (s: string) => ['approvals', s] as const,
  brief: ['brief'] as const,
}

export function useMe() {
  return useQuery({
    queryKey: qk.me,
    queryFn: async () => {
      try { const m = await api.me(); try { localStorage.setItem('pf-name', m.user.display_name.split(' ')[0] ?? '') } catch { /* ignore */ } return m } catch (e) { if (e instanceof ApiError && e.status === 401) return null; throw e }
    },
    staleTime: 60_000,
    retry: false,
  })
}
export const useRequests = (f: Parameters<typeof api.requests>[0] = {}) => useQuery({ queryKey: qk.requests(f), queryFn: () => api.requests(f) })
export const useRequest = (id: string) => useQuery({ queryKey: qk.request(id), queryFn: () => api.request(id) })
export const useApprovals = (state: 'waiting_for_me' | 'decided' = 'waiting_for_me') => useQuery({ queryKey: qk.approvals(state), queryFn: () => api.approvals(state) })
const cachedBrief = (): T.Brief | undefined => { try { return JSON.parse(localStorage.getItem('pf-brief') ?? 'null') ?? undefined } catch { return undefined } }
/** The sentence is painted from the last one seen while the fresh one loads, so the first screen never waits on the API. */
export const useBrief = () => useQuery({
  queryKey: qk.brief,
  queryFn: async () => { const b = await api.brief(); try { localStorage.setItem('pf-brief', JSON.stringify(b)) } catch { /* ignore */ } return b },
  initialData: cachedBrief,
  initialDataUpdatedAt: 0,
})
export const useCategories = () => useQuery({ queryKey: ['categories'], queryFn: () => api.categories(), staleTime: 300_000 })
export const useProjects = (kind?: 'project' | 'trip') => useQuery({ queryKey: ['projects', kind ?? 'all'], queryFn: () => api.projects(kind) })
export const useSites = () => useQuery({ queryKey: ['sites'], queryFn: () => api.sites(), staleTime: 300_000 })
export const useFx = () => useQuery({ queryKey: ['fx'], queryFn: () => api.fxRates(), staleTime: 300_000 })
export const useUsers = () => useQuery({ queryKey: ['users'], queryFn: () => api.users({ active: true }), staleTime: 120_000 })

export function invalidateWork(qc: QueryClient) {
  return Promise.all(['requests', 'request', 'approvals', 'me', 'brief', 'dashboard', 'finance', 'projects', 'audit'].map((k) => qc.invalidateQueries({ queryKey: [k] })))
}

/**
 * Mutation with one Idempotency-Key per user action. While a call is in flight a second tap is ignored;
 * after a network or 5xx failure the same key is reused on retry, after a definite 4xx answer a new key is minted.
 */
export function useAction<V, R>(fn: (v: V, key: string) => Promise<R>, opts: { onSuccess?: (r: R, v: V) => void; onError?: (e: unknown, v: V) => void; invalidate?: boolean } = {}) {
  const qc = useQueryClient()
  const keyRef = useRef<string | null>(null)
  const busy = useRef(false)
  const m = useMutation({
    mutationFn: async (v: V) => {
      keyRef.current ??= newKey()
      return fn(v, keyRef.current)
    },
    onSuccess: async (r, v) => {
      keyRef.current = null
      if (opts.invalidate !== false) await invalidateWork(qc)
      opts.onSuccess?.(r, v)
    },
    onError: (e, v) => {
      if (e instanceof ApiError && e.status < 500) keyRef.current = null
      opts.onError?.(e, v)
    },
    onSettled: () => { busy.current = false },
  })
  return {
    ...m,
    run: (v: V) => {
      if (busy.current) return
      busy.current = true
      m.mutate(v)
    },
    runAsync: async (v: V) => {
      if (busy.current) return undefined
      busy.current = true
      return m.mutateAsync(v)
    },
  }
}

export const problemText = (e: unknown): string => (e instanceof ApiError ? e.detail : e instanceof Error ? e.message : 'Something went wrong')
export type { T }
