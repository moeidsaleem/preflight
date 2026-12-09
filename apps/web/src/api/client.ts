import { newKey } from '@/lib/idempotency'
import type * as T from './types'

export class ApiError extends Error {
  status: number
  type: string
  detail: string
  traceId?: string
  errors?: { field?: string; message?: string }[]
  /** Set on a 429 for a daily AI cap. */
  cap?: { scope?: string; limit?: number; retryAfter?: number; resetsAt?: string }
  constructor(status: number, type: string, title: string, detail = '', traceId?: string, errors?: { field?: string; message?: string }[], cap?: ApiError['cap']) {
    super(detail || title)
    this.status = status
    this.type = type
    this.detail = detail || title
    this.traceId = traceId
    this.errors = errors
    this.cap = cap
  }
}

export const AI_CAP_TITLE = 'Daily reading limit reached'

/** The cap details when e is the 429 for a daily AI reading cap (per person or for everyone), else null. */
export function aiCapOf(e: unknown): (NonNullable<ApiError['cap']> & { detail: string; title: string }) | null {
  if (!(e instanceof ApiError) || e.status !== 429 || !e.type.startsWith('ai_read_cap_')) return null
  return { ...e.cap, detail: e.detail, title: AI_CAP_TITLE }
}

const BASE = '/api/v1'

export interface Receipt { user_id: string; name: string; step_kind?: string; notified_at?: string | null; first_seen_at?: string | null; last_seen_at?: string | null; via?: string | null; seen_count?: number }
export interface AdminNotification { id?: string; channel?: string; kind?: string; subject?: string; status?: string; recipient?: string; recipient_name?: string; request_number?: string; error?: string | null; created_at?: string; sent_at?: string | null; read_at?: string | null; attempts?: number }

export interface VersionInfo { version?: string; commit?: string; ai_enabled?: boolean; ai_mode?: string; demo_mode?: boolean; bus?: string }

export interface Meta {
  key?: string
  version?: number | string
}

type Q = Record<string, string | number | boolean | undefined | null | string[]>

function qs(q?: Q): string {
  if (!q) return ''
  const p = new URLSearchParams()
  for (const [k, v] of Object.entries(q)) {
    if (v === undefined || v === null || v === '') continue
    p.set(k, Array.isArray(v) ? v.join(',') : String(v))
  }
  const s = p.toString()
  return s ? `?${s}` : ''
}

async function parseProblem(res: Response): Promise<ApiError> {
  let body: { type?: string; title?: string; detail?: string; trace_id?: string; errors?: { field?: string; message?: string }[]; scope?: string; limit?: number; retry_after_seconds?: number; resets_at?: string } = {}
  try { body = await res.json() } catch { /* not json */ }
  const cap = body.scope ? { scope: body.scope, limit: body.limit, retryAfter: body.retry_after_seconds, resetsAt: body.resets_at } : undefined
  return new ApiError(res.status, body.type ?? 'error', body.title ?? res.statusText, body.detail, body.trace_id, body.errors, cap)
}

export async function call<R>(method: string, path: string, opts: { q?: Q; body?: unknown; meta?: Meta; form?: FormData } = {}): Promise<R> {
  const headers: Record<string, string> = { Accept: 'application/json' }
  const mutating = method !== 'GET'
  if (mutating) headers['Idempotency-Key'] = opts.meta?.key ?? newKey()
  if (opts.meta?.version !== undefined) headers['If-Match'] = String(opts.meta.version)
  let body: BodyInit | undefined
  if (opts.form) body = opts.form
  else if (opts.body !== undefined) {
    headers['Content-Type'] = 'application/json'
    body = JSON.stringify(opts.body)
  }
  const res = await fetch(BASE + path + qs(opts.q), { method, headers, body, credentials: 'include' })
  if (!res.ok) throw await parseProblem(res)
  if (res.status === 204 || res.status === 202) return undefined as R
  return (await res.json()) as R
}

const get = <R,>(p: string, q?: Q) => call<R>('GET', p, { q })

export const httpApi = {
  mode: 'live' as 'live' | 'mock',

  version: () => get<VersionInfo>('/version'),
  me: () => get<T.Me>('/me'),
  demoPeople: () => get<T.DemoPerson[]>('/demo/people'),
  users: (q?: { q?: string; role?: string; active?: boolean }) => get<T.User[]>('/users', q),
  sites: () => get<T.Site[]>('/sites'),
  fxRates: () => get<T.FxRate[]>('/fx-rates'),
  categories: () => get<T.Category[]>('/categories'),

  requests: (q?: { scope?: string; status?: string[]; category?: string; project?: string; q?: string; limit?: number; after?: string; site?: string; department?: string; min_usd?: number; max_usd?: number }) =>
    get<T.RequestPage>('/requests', q),
  request: (id: string) => get<T.RequestDetail>(`/requests/${id}`),
  createRequest: (input: T.RequestInput, meta?: Meta) => call<T.Request>('POST', '/requests', { body: input, meta }),
  updateDraft: (id: string, input: T.RequestInput, meta: Meta) => call<T.Request>('PATCH', `/requests/${id}`, { body: input, meta }),
  previewRoute: (id: string) => call<T.RoutePreview>('POST', `/requests/${id}/preview-route`),
  submit: (id: string, meta: Meta) => call<T.RequestDetail>('POST', `/requests/${id}/submit`, { meta }),
  cancel: (id: string, reason: string, meta: Meta) => call<T.RequestDetail>('POST', `/requests/${id}/cancel`, { body: { reason }, meta }),
  clone: (id: string, meta?: Meta) => call<T.RequestDetail>('POST', `/requests/${id}/clone`, { meta }),
  close: (id: string, meta: Meta) => call<T.RequestDetail>('POST', `/requests/${id}/close`, { meta }),
  withdrawRevision: (id: string, meta: Meta) => call<T.RequestDetail>('POST', `/requests/${id}/revisions/withdraw`, { meta }),
  receipts: (id: string) => get<Receipt[]>(`/requests/${id}/receipts`),
  markSeen: (id: string, meta?: Meta) => call<void>('POST', `/requests/${id}/seen`, { meta }),
  withdraw: (id: string, reason: string, meta: Meta) => call<T.RequestDetail>('POST', `/requests/${id}/withdraw`, { body: { reason }, meta }),
  revise: (id: string, input: T.RevisionInput, meta: Meta) => call<T.RequestDetail>('POST', `/requests/${id}/revisions`, { body: input, meta }),
  diffRevisions: (id: string, from: number, to: number) => get<T.RevisionDiff>(`/requests/${id}/revisions/diff`, { from, to }),
  addComment: (id: string, body: string, meta?: Meta) => call<T.Comment>('POST', `/requests/${id}/comments`, { body: { body }, meta }),
  uploadAttachment: (id: string, file: File, kind: 'quote' | 'invoice' | 'other', meta?: Meta) => {
    const form = new FormData()
    form.set('file', file)
    form.set('kind', kind)
    return call<T.Attachment>('POST', `/requests/${id}/attachments`, { form, meta })
  },
  extract: (file: File, meta?: Meta) => {
    const form = new FormData()
    form.set('file', file)
    return call<T.Extraction>('POST', '/extract', { form, meta })
  },

  approvals: (state: 'waiting_for_me' | 'decided' = 'waiting_for_me') => get<T.ApprovalCard[]>('/approvals', { state }),
  approve: (stepId: string, body: { comment?: string; revision_hash?: string; on_behalf_of?: string; confirm_hold?: boolean }, meta: Meta) =>
    call<T.RequestDetail>('POST', `/approvals/${stepId}/approve`, { body, meta }),
  reject: (stepId: string, body: { reason: string; preset?: string; request_changes?: boolean; on_behalf_of?: string }, meta: Meta) =>
    call<T.RequestDetail>('POST', `/approvals/${stepId}/reject`, { body, meta }),
  approval: (stepId: string) => get<T.ApprovalCard>(`/approvals/${stepId}`),
  openApproval: (stepId: string, meta?: Meta) => call<T.RequestDetail>('POST', `/approvals/${stepId}/open`, { meta }),
  actionLink: (token: string) => get<T.ApprovalCard>(`/action-links/${encodeURIComponent(token)}`),

  delegations: () => get<T.Delegation[]>('/delegations'),
  createDelegation: (input: { delegator_id?: string; delegate_id: string; starts_at: string; ends_at: string; reason?: string }, meta?: Meta) =>
    call<T.Delegation>('POST', '/delegations', { body: input, meta }),
  revokeDelegation: (id: string, meta?: Meta) => call<void>('DELETE', `/delegations/${id}`, { meta }),
  delegationCandidates: (forUser?: string) => get<T.UserRef[]>('/delegations/candidates', { for: forUser }),
  delegationAllowed: () => get<{ delegator_id: string; delegate_id: string }[]>('/admin/delegation-allowed'),
  putDelegationAllowed: (rows: { delegator_id: string; delegate_id: string }[], meta?: Meta) => call<void>('PUT', '/admin/delegation-allowed', { body: rows, meta }),

  financeQueue: (stage?: string) => get<T.FinanceQueue>('/finance/queue', { stage }),
  recordInvoice: (id: string, body: { invoice_ref: string; invoice_amount?: T.Money }, meta: Meta) => call<T.RequestDetail>('POST', `/finance/requests/${id}/invoice`, { body, meta }),
  acknowledge: (id: string, meta: Meta) => call<T.RequestDetail>('POST', `/finance/requests/${id}/acknowledge`, { meta }),
  pay: (id: string, body: T.PaymentInput, meta: Meta) => call<T.RequestDetail>('POST', `/finance/requests/${id}/pay`, { body, meta }),
  uploadInvoice: (file: File, meta?: Meta) => {
    const form = new FormData()
    form.set('file', file)
    return call<T.InvoiceUpload>('POST', '/finance/invoices', { form, meta })
  },
  decideMatch: (attachmentId: string, requestId: string, decision: 'confirm' | 'reject', meta?: Meta) =>
    call<T.RequestDetail>('POST', `/finance/invoices/${attachmentId}/matches/${requestId}`, { body: { decision }, meta }),

  dashboard: (q?: { group_by?: string; from?: string; to?: string }) => get<T.DashboardSummary>('/dashboard/summary', q),
  brief: () => get<T.Brief>('/dashboard/brief'),
  spendMap: () => get<T.SpendMap>('/dashboard/map'),
  projects: (kind?: 'project' | 'trip') => get<T.Project[]>('/projects', { kind }),
  project: (id: string) => get<T.Project & { requests?: T.RequestSummary[] }>(`/projects/${id}`),
  createProject: (input: { kind: 'project' | 'trip'; code: string; name: string; budget_usd_minor?: number; site_id?: string }, meta?: Meta) =>
    call<T.Project>('POST', '/projects', { body: input, meta }),

  policies: () => get<T.Policy[]>('/admin/policies'),
  createPolicy: (input: { config: T.PolicyConfig; note: string }, meta?: Meta) => call<T.Policy>('POST', '/admin/policies', { body: input, meta }),
  replaceCategories: (rows: T.Category[], meta?: Meta) => call<T.Category[]>('PUT', '/categories', { body: rows, meta }),
  updateUser: (id: string, patch: { roles?: T.Role[]; manager_id?: string | null; active?: boolean }, meta?: Meta) =>
    call<T.User>('PATCH', `/admin/users/${id}`, { body: patch, meta }),
  putFxRate: (r: T.FxRate, meta?: Meta) => call<T.FxRate>('PUT', '/fx-rates', { body: r, meta }),
  adminNotifications: () => get<AdminNotification[]>('/admin/notifications'),
  runRenewals: (meta?: Meta) => call<Record<string, unknown>>('POST', '/admin/jobs/renewals/run', { meta }),
  runEscalations: (meta?: Meta) => call<Record<string, unknown>>('POST', '/admin/jobs/escalations/run', { meta }),
  notificationSettings: () => get<T.NotificationSettings>('/admin/notification-settings'),
  putNotificationSettings: (s: T.NotificationSettings, meta?: Meta) => call<T.NotificationSettings>('PUT', '/admin/notification-settings', { body: s, meta }),
  scimStatus: () => get<T.ScimStatus>('/admin/scim-status'),
  deadLetters: () => get<T.DeadLetter[]>('/admin/dead-letters'),
  replayDeadLetter: (id: string, meta?: Meta) => call<void>('POST', `/admin/dead-letters/${id}/replay`, { meta }),
  rebuildProjections: (meta?: Meta) => call<void>('POST', '/admin/projections/rebuild', { meta }),

  notifications: () => get<T.Notification[]>('/notifications'),
  markRead: (id: string, meta?: Meta) => call<void>('POST', `/notifications/${id}/read`, { meta }),

  audit: (q?: { request_id?: string; actor_id?: string; action?: string; from?: string; to?: string; after?: number; limit?: number }) => get<T.AuditPage>('/audit', q),
  verifyAudit: () => get<T.ChainVerification>('/audit/verify'),
  auditCsvUrl: () => `${BASE}/audit/export.csv`,

  signIn: (hint?: string) => {
    let next = ''
    try { next = sessionStorage.getItem('pf-next') ?? '' } catch { /* ignore */ }
    const q = new URLSearchParams()
    if (hint) q.set('login_hint', hint)
    if (next && next.startsWith('/') && !next.startsWith('/sign-in')) q.set('return_to', next)
    const s = q.toString()
    window.location.href = `/auth/login${s ? `?${s}` : ''}`
  },
  signOut: async () => {
    // POST only: a link or an image on another site cannot sign anyone out
    try {
      const res = await fetch('/auth/logout', { method: 'POST', credentials: 'include', headers: { Accept: 'application/json' } })
      const { end_session_url } = (await res.json()) as { end_session_url?: string }
      window.location.href = end_session_url ?? '/'
    } catch {
      window.location.href = '/'
    }
  },
}

export type Api = typeof httpApi
