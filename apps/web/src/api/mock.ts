import { ApiError, type Api, type Meta } from './client'
import { CATEGORIES, DEPTS, FX, PROJECTS, SITES, STORIES, U, uid } from './mock-data'
import type * as T from './types'

/* In-memory stand-in for the Preflight API, enabled with VITE_MOCK=1.
   It follows the contract shapes and a simplified version of the engine so every screen works without a server. */

const NOW = new Date('2026-12-08T06:30:00Z').getTime()
const iso = (offsetH: number) => new Date(NOW + offsetH * 3600_000).toISOString()
const ref = (u: T.User): T.UserRef => ({ id: u.id, display_name: u.display_name, title: u.title })
const byId = (id: string) => Object.values(U).find((u) => u.id === id)!
const money = (amount_minor: number, currency: string): T.Money => ({ amount_minor, currency })
const err = (status: number, type: string, detail: string) => new ApiError(status, type, type, detail)
const delay = <R,>(v: R, ms = 40): Promise<R> => new Promise((r) => setTimeout(() => r(structuredClone(v)), ms))

const policy: T.PolicyConfig = {
  coo_threshold_usd_minor: 500000, travel_threshold_usd_minor: 1000000, revision_tolerance_pct: 10,
  split_window_days: 30, reminder_hours: 24, escalation_hours: 48, hold_to_confirm_usd_minor: 500000, quote_required: true,
}
let policies: T.Policy[] = [{ version: 1, effective_from: iso(-24 * 30), created_by_name: 'Karim Saleh', note: 'Initial draft policy', config: { ...policy }, active: true }]

interface Row { d: T.RequestDetail; hash: number }
const rows: Row[] = []
let seq = 100
let auditSeq = 0
const audit: T.AuditEntry[] = []
const hashOf = (s: string) => {
  let h = 2166136261
  for (let i = 0; i < s.length; i++) { h ^= s.charCodeAt(i); h = Math.imul(h, 16777619) }
  return (h >>> 0).toString(16).padStart(8, '0').repeat(8)
}
function log(action: string, actor: T.User | null, d: T.RequestDetail | null, data: Record<string, unknown> = {}, onBehalf?: T.User | null, at = iso(0)) {
  const prev = audit[audit.length - 1]?.hash ?? '0'.repeat(64)
  const e: T.AuditEntry = {
    seq: ++auditSeq, ts: at, actor: actor ? ref(actor) : null, actor_role: actor?.roles[1] ?? 'requester',
    on_behalf_of: onBehalf ? ref(onBehalf) : null, action, entity_type: 'request', entity_id: d?.id ?? null, request_id: d?.id ?? null,
    data: { number: d?.number, ...data }, prev_hash: prev, hash: '',
  }
  e.hash = hashOf(prev + JSON.stringify([e.seq, e.ts, e.action, e.actor?.id, e.data]))
  audit.push(e)
  if (d) d.timeline.push(e)
}

const currentKey: string | null = (() => { try { return localStorage.getItem('pf-mock-user') } catch { return null } })()
const current = (): T.User => {
  const u = Object.values(U).find((x) => x.email === currentKey)
  if (!u) throw err(401, 'unauthenticated', 'Sign in required')
  return u
}
const siteOf = (u: T.User) => SITES.find((s) => s.id === u.site_id)!

function route(requester: T.User, c: T.Category, totalUsd: number): { steps: T.Step[]; notes: string[]; blockers: string[]; threshold: number } {
  const cfg = policies.find((p) => p.active)!.config
  const threshold = c.requires_tag === 'trip' ? cfg.travel_threshold_usd_minor : cfg.coo_threshold_usd_minor
  const notes: string[] = []
  const blockers: string[] = []
  const wanted: { kind: T.StepKind; user: T.User | undefined; why: string }[] = []
  const mgr = requester.manager_id ? byId(requester.manager_id) : undefined
  wanted.push({ kind: 'line_manager', user: mgr, why: 'Line manager approves every request' })
  if (c.is_it) wanted.push({ kind: 'it', user: U.daniel, why: 'IT category: reviewed at any amount' })
  if (totalUsd >= threshold) wanted.push({ kind: 'coo', user: U.nadia, why: `Total commitment is at or above ${threshold / 100} USD` })
  const steps: T.Step[] = []
  const seen = new Map<string, number>()
  wanted.forEach((w, i) => {
    if (!w.user) { blockers.push('No approver found for ' + w.kind); return }
    if (w.user.id === requester.id) { blockers.push('Self-approval is not allowed: you cannot approve your own request'); return }
    const dup = seen.get(w.user.id)
    const s: T.Step = {
      id: uid('5e01', ++seq), seq: i + 1, kind: w.kind, approver: ref(w.user), status: dup ? 'skipped' : 'waiting', why: w.why,
      skip_reason: dup ? `${w.user.display_name} already approves in step ${dup}` : null, covers_step_ids: [],
    }
    if (!dup) seen.set(w.user.id, i + 1)
    else notes.push(s.skip_reason!)
    steps.push(s)
  })
  const first = steps.find((s) => s.status === 'waiting')
  if (first) first.status = 'pending'
  return { steps, notes, blockers, threshold }
}

function summarize(d: T.RequestDetail): T.RequestSummary {
  const done = d.steps.filter((s) => (s.status === 'approved' || s.status === 'skipped') && !s.superseded).length
  const live = d.steps.filter((s) => !s.superseded)
  const cur = live.find((s) => s.status === 'pending')
  return {
    id: d.id, number: d.number, title: d.title, status: d.status, version: d.version, requester: d.requester, amount: d.amount,
    total_usd_minor: d.total_usd_minor, category: d.category, project: d.project, sensitive: d.sensitive,
    rail: { done, total: live.length, current: cur?.approver.display_name ?? null }, created_at: d.created_at, submitted_at: d.submitted_at,
  }
}

function permissions(d: T.RequestDetail, me: T.User): T.RequestDetail['permissions'] {
  const mine = d.steps.find((s) => s.status === 'pending' && !s.superseded && (s.approver.id === me.id || delegatedTo(s.approver.id, me.id)))
  const own = d.requester.id === me.id
  return {
    can_edit: own && (d.status === 'draft' || d.status === 'changes_requested'),
    can_submit: own && (d.status === 'draft' || d.status === 'changes_requested'),
    can_withdraw: own && ['submitted', 'in_review', 'changes_requested', 'draft'].includes(d.status),
    can_revise: own && d.status === 'approved',
    can_approve_step_id: mine && !own ? mine.id : null,
    can_acknowledge: me.roles.includes('finance') && !!d.timeline.length && d.status === 'approved' && d.steps.some((s) => s.kind === 'finance_ack' && s.status === 'pending'),
    can_pay: me.roles.includes('finance') && !own && ['approved', 'invoiced'].includes(d.status),
    can_cancel: (own || me.roles.includes('finance')) && d.status === 'approved',
    can_record_invoice: me.roles.includes('finance') && d.status === 'approved',
    can_close: me.roles.includes('finance') && d.status === 'paid',
    can_comment: true,
    acting_for: null,
    why_not: own ? { can_approve: 'you cannot approve your own request' } : {},
  }
}

let tampered = false
let delegations: T.Delegation[] = [{
  id: uid('de1e', 1), delegator: ref(U.nadia!), delegate: ref(U.omar!), starts_at: iso(-24), ends_at: iso(24 * 3), reason: 'Away: Dubai to Johannesburg', state: 'active',
}]
const delegatedTo = (fromId: string, toId: string) => delegations.some((d) => d.state === 'active' && d.delegator.id === fromId && d.delegate.id === toId)
const allowed: Record<string, string[]> = { [U.nadia!.id]: [U.omar!.id, U.priya!.id] }

function visible(d: T.RequestDetail, me: T.User): boolean {
  const r = me.roles
  const isApprover = d.steps.some((s) => s.approver.id === me.id || delegatedTo(s.approver.id, me.id))
  const own = d.requester.id === me.id
  if (d.sensitive) return own || isApprover || r.includes('finance') || r.includes('coo')
  if (r.includes('coo') || r.includes('finance') || r.includes('admin') || r.includes('auditor')) return true
  if (own || isApprover) return true
  const requester = byId(d.requester.id)
  if (r.includes('dept_head') && requester.department_id === me.department_id) return true
  let cur: T.User | undefined = requester
  for (let i = 0; i < 5 && cur?.manager_id; i++) { if (cur.manager_id === me.id) return r.includes('manager'); cur = byId(cur.manager_id) }
  return false
}

interface Seed { n: number; title: string; who: string; cat: string; proj?: number; amount: [number, string]; term?: number; perMonth?: boolean; vendor: string; status: T.RequestStatus; ageH: number; approvedSteps?: number; rejectReason?: string; sensitive?: boolean; noQuote?: string; recurring?: boolean; flags?: { split?: boolean; atf?: boolean }; paid?: string; revisionPct?: number; comment?: string }

function build(s: Seed): void {
  const requester = U[s.who]!
  const c = CATEGORIES.find((x) => x.code === s.cat)!
  const rate = FX[s.amount[1]]!
  const minor = Math.round(s.amount[0] * 100)
  const exp = 2
  const usd = Math.round((minor / 10 ** exp) * rate * 100)
  const term = s.term ?? 1
  const total = s.perMonth ? usd * term : usd
  const { steps, notes, threshold } = route(requester, c, total)
  void notes; void threshold
  const created = iso(-s.ageH)
  const project = s.proj ? PROJECTS[s.proj - 1]! : null
  const rev: T.Revision = {
    id: uid('7e71', s.n), rev_no: 1, title: s.title, description: '', vendor: s.vendor, amount: money(minor, s.amount[1]), amount_is_per_month: !!s.perMonth,
    fx_rate: String(rate), amount_usd_minor: usd, total_usd_minor: total, term_months: term, no_quote_reason: s.noQuote ?? null, change_reason: 'Initial request',
    created_by: requester.id, created_at: created, content_hash: hashOf('rev' + s.n),
  }
  const d: T.RequestDetail = {
    id: uid('4e01', s.n), number: `PF-${2600 + s.n}`, title: s.title, status: s.status, version: 1, requester: ref(requester), amount: rev.amount,
    total_usd_minor: total, category: c, project, sensitive: !!s.sensitive, created_at: created, submitted_at: created, revision: rev,
    description: `${s.title}. Raised from ${siteOf(requester).name}.`, vendor: s.vendor, site_id: requester.site_id ?? undefined, policy_version: 1,
    split_flag: !!s.flags?.split, after_the_fact: !!s.flags?.atf, recurring: !!s.recurring, renewal_date: s.recurring ? '2027-03-01' : null, approved_revision_no: null,
    steps, revisions: [rev], comments: [], attachments: [], payments: [], invoice_matches: [], timeline: [],
    consequence: null, recommendation: { verdict: 'within_policy', checks: [] }, permissions: {},
  }
  if (!s.noQuote) d.attachments.push({ id: uid('a770', s.n), request_id: d.id, kind: 'quote', filename: `quote-${s.vendor.toLowerCase().replace(/[^a-z]/g, '-')}.pdf`, content_type: 'application/pdf', size_bytes: 184220, extraction_status: 'done', created_at: created, extraction: { model: 'claude-sonnet-5-5', confidence: 0.94, fields: { supplier: { value: s.vendor, confidence: 0.97 }, amount: { value: rev.amount, confidence: 0.95 } } } })
  log('request.submitted', requester, d, { total_usd_minor: total }, null, created)
  const live = d.steps
  const approveN = s.approvedSteps ?? (['approved', 'paid', 'invoiced', 'closed', 'revision_pending'].includes(s.status) ? live.length : 0)
  let k = 0
  for (const st of live) {
    if (st.status === 'skipped') continue
    if (k < approveN) {
      st.status = 'approved'; st.decided_at = iso(-s.ageH + 2 + k * 3); st.decided_by = st.approver
      if (st.approver.id === U.nadia!.id && s.who === 'omar-cover') st.on_behalf_of = ref(U.nadia!)
      log('step.approved', byId(st.approver.id), d, { step: st.kind }, null, st.decided_at)
      k++
    } else break
  }
  if (s.status === 'rejected') {
    const st = live.find((x) => x.status === 'pending' || x.status === 'waiting')
    if (st) { st.status = 'rejected'; st.decided_by = st.approver; st.decision_reason = s.rejectReason; st.decided_at = iso(-s.ageH + 5); log('step.rejected', byId(st.approver.id), d, { reason: s.rejectReason }, null, st.decided_at) }
  }
  if (['approved', 'paid', 'invoiced', 'closed'].includes(s.status)) d.approved_revision_no = 1
  if (['submitted', 'in_review'].includes(s.status)) {
    live.forEach((x) => { if (x.status === 'pending') x.status = 'waiting' })
    const next = live.find((x) => x.status === 'waiting')
    if (next) next.status = 'pending'
    d.status = 'in_review'
  }
  if (s.paid) {
    d.payments!.push({ id: uid('9a1d', s.n), invoice_ref: s.paid, invoice_amount: d.amount, paid_amount: d.amount, paid_usd_minor: usd, paid_at: iso(-s.ageH + 40), recorded_by: ref(U.sofia!), created_at: iso(-s.ageH + 40) })
    log('payment.recorded', U.sofia!, d, { invoice_ref: s.paid }, null, iso(-s.ageH + 40))
  }
  if (s.revisionPct) {
    const nextAmount = Math.round(minor * (1 + s.revisionPct / 100))
    const r2: T.Revision = { ...rev, id: uid('7e72', s.n), rev_no: 2, amount: money(nextAmount, s.amount[1]), amount_usd_minor: Math.round(usd * (1 + s.revisionPct / 100)), total_usd_minor: Math.round(total * (1 + s.revisionPct / 100)), change_reason: 'Supplier updated the quote', created_at: iso(-s.ageH + 30), content_hash: hashOf('rev2' + s.n) }
    d.revisions.push(r2); d.revision = r2; d.amount = r2.amount; d.total_usd_minor = r2.total_usd_minor
    if (s.revisionPct > 10) {
      d.status = 'revision_pending'
      d.steps.forEach((x) => { x.superseded = true })
      const r = route(requester, c, r2.total_usd_minor)
      r.steps.forEach((x) => { x.seq += 10 })
      d.steps.push(...r.steps)
    } else {
      d.steps.push({ id: uid('5e0f', s.n), seq: 20, kind: 'finance_ack', approver: ref(U.tom!), status: 'pending', why: 'Increase within tolerance: Finance acknowledges', covers_step_ids: [] })
    }
    d.version = 2
    log('revision.created', requester, d, { rev_no: 2, delta_pct: s.revisionPct }, null, iso(-s.ageH + 30))
  }
  if (s.comment) d.comments.push({ id: uid('c0c0', s.n), author: ref(U[s.who]!), body: s.comment, created_at: iso(-s.ageH + 1) })
  finishBrief(d)
  rows.push({ d, hash: 0 })
}

function finishBrief(d: T.RequestDetail) {
  const p = d.project
  if (p?.budget_usd_minor) {
    const after = p.committed_usd_minor ?? 0
    d.consequence = `Takes ${d.category.name} on ${p.name} to USD ${Math.round(after / 100).toLocaleString('en-US')} of ${Math.round(p.budget_usd_minor / 100).toLocaleString('en-US')}`
  } else d.consequence = `Adds USD ${Math.round(d.total_usd_minor / 100).toLocaleString('en-US')} to ${d.category.name}`
  const checks = [
    { label: 'Route follows policy', ok: true, detail: 'Policy version ' + (d.policy_version ?? 1) },
    { label: 'Quote attached', ok: d.attachments.some((a) => a.kind === 'quote') || !!d.revision.no_quote_reason, detail: d.revision.no_quote_reason ?? '' },
    { label: 'No split purchase detected', ok: !d.split_flag },
  ]
  d.recommendation = { verdict: checks.every((c) => c.ok) ? 'within_policy' : 'needs_attention', checks }
}

const SEEDS: Seed[] = [
  { n: 1, title: 'Starlink backhaul for Kolwezi plant', who: 'amara', cat: 'it-sw', proj: 2, amount: [12000, 'USD'], term: 36, perMonth: true, vendor: 'Starlink Business', status: 'in_review', ageH: 50, approvedSteps: 2 },
  { n: 2, title: 'ATLAS licence, finance system, three years', who: 'tom', cat: 'it-sw', proj: 1, amount: [3400, 'USD'], term: 36, perMonth: true, vendor: 'Ledgerline Software', status: 'in_review', ageH: 30, approvedSteps: 1 },
  { n: 3, title: 'Laptops for Lubumbashi engineering team', who: 'lucas', cat: 'it-hw', amount: [18600, 'USD'], vendor: 'Dell Technologies', status: 'in_review', ageH: 7 },
  { n: 4, title: 'Safety training, process operators', who: 'grace', cat: 'train', amount: [9800000, 'TZS'], vendor: 'Nile Safety Institute', status: 'in_review', ageH: 20 },
  { n: 5, title: 'Reprocessing study lab fees', who: 'priya', cat: 'prof', proj: 3, amount: [42000, 'USD'], vendor: 'Mintek Labs', status: 'in_review', ageH: 26 },
  { n: 6, title: 'Pump spares for Kolwezi circuit', who: 'amara', cat: 'equip', amount: [6200, 'USD'], vendor: 'Weir Minerals', status: 'approved', ageH: 120 },
  { n: 7, title: 'Mining Indaba delegation, four travellers', who: 'joseph', cat: 'travel', proj: 5, amount: [14800, 'USD'], vendor: 'Emirates Corporate', status: 'approved', ageH: 160, paid: undefined },
  { n: 8, title: 'Visa fees, Lubumbashi to Dubai transfer', who: 'leila', cat: 'other', amount: [350, 'USD'], vendor: 'Dubai Immigration', status: 'approved', ageH: 90, noQuote: 'Official fee, no quote issued' },
  { n: 9, title: 'Freight, copper cathode, Dar es Salaam', who: 'grace', cat: 'logi', amount: [31000, 'USD'], vendor: 'Maersk Logistics', status: 'paid', ageH: 300, paid: 'MSK-88231' },
  { n: 10, title: 'Site network switch replacement', who: 'lucas', cat: 'it-hw', amount: [2400, 'USD'], vendor: 'Cisco Partner', status: 'invoiced', ageH: 200 },
  { n: 11, title: 'Executive coaching programme', who: 'fatima', cat: 'prof', amount: [8800, 'USD'], vendor: 'Kestrel Partners', status: 'approved', ageH: 80, sensitive: true },
  { n: 12, title: 'Marketing booth, Indaba', who: 'hassan', cat: 'mkt', amount: [6400, 'USD'], vendor: 'Expo Display Co', status: 'rejected', ageH: 70, rejectReason: 'Need a second quote and the event budget owner.' },
  { n: 13, title: 'Cloud hosting, process historian', who: 'karim', cat: 'it-sw', proj: 1, amount: [1100, 'USD'], term: 12, perMonth: true, vendor: 'Azure', status: 'approved', ageH: 400, recurring: true },
  { n: 14, title: 'Safety audit, tailings dam', who: 'amara', cat: 'prof', amount: [4800, 'USD'], vendor: 'Golder Associates', status: 'approved', ageH: 240, revisionPct: 5 },
  { n: 15, title: 'Crusher liner set', who: 'amara', cat: 'equip', amount: [4200, 'USD'], vendor: 'Metso', status: 'approved', ageH: 220, revisionPct: 60 },
  { n: 16, title: 'Trading mission, Nairobi, four travellers', who: 'hassan', cat: 'travel', proj: 7, amount: [9600, 'USD'], vendor: 'Kenya Airways', status: 'in_review', ageH: 14 },
  { n: 17, title: 'Procurement software seats', who: 'leila', cat: 'it-sw', proj: 4, amount: [2400, 'USD'], term: 12, perMonth: true, vendor: 'Coupa', status: 'in_review', ageH: 9, flags: { split: true } },
  { n: 18, title: 'Emergency generator hire, after the fact', who: 'amara', cat: 'equip', amount: [3800, 'USD'], vendor: 'Aggreko', status: 'approved', ageH: 150, flags: { atf: true } },
]

function init() {
  if (rows.length) return
  SEEDS.forEach(build)
  // Seed Leila's IT request so the CDF scenario reads from a real record
  build({ n: 19, title: 'Network monitoring subscription', who: 'leila', cat: 'it-sw', proj: 2, amount: [35_000_000, 'CDF'], term: 12, perMonth: true, vendor: 'Datadog', status: 'in_review', ageH: 5 })
  // One approval done on behalf of Nadia by Omar for the audit trail
  const r = rows.find((x) => x.d.number === 'PF-2605')!.d
  const st = r.steps.find((s) => s.kind === 'coo')
  if (st) { st.on_behalf_of = ref(U.nadia!); st.decided_by = ref(U.omar!) }
  const nadiaAway = rows.find((x) => x.d.number === 'PF-2602')!.d
  void nadiaAway
}
init()

const find = (id: string) => {
  const r = rows.find((x) => x.d.id === id)
  if (!r) throw err(404, 'not_found', 'Request not found')
  return r.d
}
const guardVersion = (d: T.RequestDetail, meta?: Meta) => {
  if (meta?.version !== undefined && Number(meta.version) !== d.version)
    throw err(412, 'stale_revision', 'This request changed after you opened it. Reload to see the current version.')
}
const withPerms = (d: T.RequestDetail, me = current()): T.RequestDetail => { d.permissions = permissions(d, me); return d }
const done = <R,>(v: R, ms?: number) => delay(v, ms)

const seen = new Map<string, unknown>()
async function once<R>(meta: Meta | undefined, fn: () => R): Promise<R> {
  if (meta?.key && seen.has(meta.key)) return delay(seen.get(meta.key) as R)
  const v = fn()
  if (meta?.key) seen.set(meta.key, structuredClone(v))
  return delay(v)
}

function advance(d: T.RequestDetail) {
  const live = d.steps.filter((s) => !s.superseded)
  const next = live.find((s) => s.status === 'waiting')
  if (live.some((s) => s.status === 'rejected')) return
  if (next && !live.some((s) => s.status === 'pending')) next.status = 'pending'
  if (!live.some((s) => s.status === 'pending' || s.status === 'waiting')) {
    d.status = 'approved'
    d.approved_revision_no = d.revision.rev_no
  } else d.status = 'in_review'
}

function matchesFor(): T.InvoiceMatch[] {
  return rows.filter((r) => r.d.status === 'approved' || r.d.status === 'invoiced').slice(0, 3).map((r, i) => ({
    attachment_id: uid('a771', i + 1), request_id: r.d.id, request_number: r.d.number, title: r.d.title, score: [0.97, 0.82, 0.64][i] ?? 0.6,
    reasons: ['Supplier matches', 'Amount within 1%', i === 2 ? 'Currency differs' : 'Dates align'], status: 'suggested',
  }))
}

export const mockApi: Api = {
  mode: 'mock',

  me: () => { const u = current(); const pending = [...rows].filter((r) => visible(r.d, u) && r.d.steps.some((s) => s.status === 'pending' && !s.superseded && (s.approver.id === u.id || delegatedTo(s.approver.id, u.id)))).length
    return done<T.Me>({ user: u, roles: u.roles, delegations_in: delegations.filter((d) => d.delegate.id === u.id && d.state === 'active'), unread_notifications: 2, pending_count: pending, policy: policies.find((p) => p.active)!.config }) },
  version: () => done({ version: 'mock', commit: 'mock', ai_enabled: true, ai_mode: 'demo', demo_mode: true, bus: 'postgres' }),
  demoPeople: () => done(Object.entries(U).map(([key, u]) => ({ id: u.id, email: u.email, display_name: u.display_name, title: u.title ?? '', roles: u.roles, story: STORIES[key], password_hint: 'preflight', login_url: `/auth/login?login_hint=${u.email}` }))),
  users: (q) => done(Object.values(U).filter((u) => (!q?.q || u.display_name.toLowerCase().includes(q.q.toLowerCase())) && (!q?.role || u.roles.includes(q.role as T.Role)))),
  sites: () => done(SITES),
  fxRates: () => done(Object.entries(FX).map(([currency, r]) => ({ currency, usd_per_unit: String(r), as_of: '2026-12-01' }))),
  categories: () => done(CATEGORIES),

  requests: (q) => {
    const me = current()
    let list = rows.map((r) => r.d).filter((d) => visible(d, me))
    if (q?.scope === 'mine') list = list.filter((d) => d.requester.id === me.id)
    if (q?.scope === 'team') list = list.filter((d) => d.requester.id !== me.id)
    if (q?.scope === 'department') list = list.filter((d) => byId(d.requester.id).department_id === me.department_id)
    if (q?.status?.length) list = list.filter((d) => q.status!.includes(d.status))
    if (q?.project) list = list.filter((d) => d.project?.id === q.project)
    if (q?.category) list = list.filter((d) => d.category.id === q.category)
    if (q?.site) list = list.filter((d) => d.site_id === q.site)
    if (q?.q) list = list.filter((d) => (d.title + d.number + d.vendor).toLowerCase().includes(q.q!.toLowerCase()))
    list.sort((a, b) => b.created_at.localeCompare(a.created_at))
    return done({ items: list.map(summarize), next: null, total: list.length })
  },
  request: (id) => { const me = current(); const d = find(id); if (!visible(d, me)) throw err(404, 'not_found', 'Request not found'); return done(withPerms(d, me)) },
  createRequest: (input, meta) => once(meta, () => {
    const me = current()
    const c = CATEGORIES.find((x) => x.id === input.category_id)!
    const rate = FX[input.amount.currency] ?? 1
    const exp = 2
    const usd = Math.round((input.amount.amount_minor / 10 ** exp) * rate * 100)
    const total = input.amount_is_per_month ? usd * input.term_months : usd
    const id = uid('4e01', ++seq)
    const rev: T.Revision = { id: uid('7e71', seq), rev_no: 1, title: input.title, description: input.description ?? '', vendor: input.vendor ?? '', amount: input.amount, amount_is_per_month: !!input.amount_is_per_month, fx_rate: String(rate), amount_usd_minor: usd, total_usd_minor: total, term_months: input.term_months, no_quote_reason: input.no_quote_reason ?? null, quote_attachment_id: input.quote_attachment_id ?? null, change_reason: 'Initial request', created_by: me.id, created_at: iso(0), content_hash: hashOf('r' + seq) }
    const d: T.RequestDetail = { id, number: `PF-${2600 + seq}`, title: input.title, status: 'draft', version: 1, requester: ref(me), amount: input.amount, total_usd_minor: total, category: c, project: PROJECTS.find((p) => p.id === input.project_id) ?? null, sensitive: !!input.sensitive, created_at: iso(0), submitted_at: null, revision: rev, description: input.description ?? '', vendor: input.vendor ?? '', site_id: me.site_id ?? undefined, policy_version: 1, split_flag: false, after_the_fact: !!input.after_the_fact, recurring: !!input.recurring, renewal_date: input.renewal_date ?? null, approved_revision_no: null, steps: [], revisions: [rev], comments: [], attachments: [], payments: [], invoice_matches: [], timeline: [], consequence: null, recommendation: { verdict: 'within_policy', checks: [] }, permissions: {} }
    const same = rows.filter((r) => r.d.requester.id === me.id && r.d.vendor === d.vendor && r.d.id !== id)
    const thr = policies.find((p) => p.active)!.config.coo_threshold_usd_minor
    d.split_flag = same.length > 0 && same.reduce((a, r) => a + r.d.total_usd_minor, total) >= thr && total < thr
    finishBrief(d)
    rows.push({ d, hash: 0 })
    log('request.created', me, d)
    return withPerms(d, me)
  }),
  updateDraft: (id, input) => { const d = find(id); d.title = input.title; d.revision = { ...d.revision, no_quote_reason: input.no_quote_reason ?? null, quote_attachment_id: input.quote_attachment_id ?? null, vendor: input.vendor ?? d.vendor }; d.revisions[d.revisions.length - 1] = d.revision; d.vendor = input.vendor ?? d.vendor; return done(withPerms(d)) },
  previewRoute: (id) => {
    const d = find(id); const requester = byId(d.requester.id)
    const r = route(requester, d.category, d.total_usd_minor)
    return done<T.RoutePreview>({ steps: r.steps, policy_version: 1, threshold_applied_usd_minor: r.threshold, total_usd_minor: d.total_usd_minor, split_flag: !!d.split_flag, notes: r.notes, blockers: r.blockers })
  },
  submit: (id, meta) => once(meta, () => {
    const me = current(); const d = find(id)
    if (!d.attachments.some((a) => a.kind === 'quote') && !d.revision.no_quote_reason && !d.revision.quote_attachment_id) throw err(422, 'quote_required', 'Attach a quote or give a reason there is none')
    const r = route(byId(d.requester.id), d.category, d.total_usd_minor)
    if (r.blockers.length) throw err(422, r.blockers[0]!.includes('Self') ? 'self_approval' : 'no_route', r.blockers[0]!)
    d.steps = r.steps; d.status = 'in_review'; d.submitted_at = iso(0); d.version += 1; d.policy_version = policies.find((p) => p.active)!.version
    log('request.submitted', me, d, { total_usd_minor: d.total_usd_minor })
    return withPerms(d, me)
  }),
  withdraw: (id, reason, meta) => once(meta, () => { const d = find(id); d.status = 'withdrawn'; d.version += 1; log('request.withdrawn', current(), d, { reason }); return withPerms(d) }),
  revise: (id, input, meta) => once(meta, () => {
    const me = current(); const d = find(id); guardVersion(d, meta)
    const exp = 2
    const usd = Math.round((input.amount.amount_minor / 10 ** exp) * (FX[input.amount.currency] ?? 1) * 100)
    const total = input.amount_is_per_month ? usd * input.term_months : usd
    const approved = d.revisions.find((r) => r.rev_no === d.approved_revision_no) ?? d.revision
    const pct = ((total - approved.total_usd_minor) / approved.total_usd_minor) * 100
    const rev: T.Revision = { ...d.revision, id: uid('7e72', ++seq), rev_no: d.revisions.length + 1, amount: input.amount, amount_usd_minor: usd, total_usd_minor: total, term_months: input.term_months, change_reason: input.change_reason, created_at: iso(0), created_by: me.id, content_hash: hashOf('r' + seq) }
    d.revisions.push(rev); d.revision = rev; d.version += 1
    const tol = policies.find((p) => p.active)!.config.revision_tolerance_pct
    if (pct <= 0) log('revision.created', me, d, { rev_no: rev.rev_no, outcome: 'decrease', delta_pct: pct })
    else if (pct <= tol) { d.steps.push({ id: uid('5e0f', ++seq), seq: 20, kind: 'finance_ack', approver: ref(U.tom!), status: 'pending', why: `Increase of ${pct.toFixed(1)}% is within the ${tol}% tolerance: Finance acknowledges`, covers_step_ids: [] }); log('revision.created', me, d, { rev_no: rev.rev_no, outcome: 'finance_ack', delta_pct: pct }) }
    else {
      d.status = 'revision_pending'; d.steps.forEach((s) => { s.superseded = true })
      const r = route(byId(d.requester.id), d.category, total); r.steps.forEach((s) => { s.seq += 10 }); d.steps.push(...r.steps)
      log('revision.created', me, d, { rev_no: rev.rev_no, outcome: 'reapproval', delta_pct: pct })
    }
    return withPerms(d, me)
  }),
  diffRevisions: (id, from, to) => {
    const d = find(id); const a = d.revisions.find((r) => r.rev_no === from) ?? d.revisions[0]!; const b = d.revisions.find((r) => r.rev_no === to) ?? d.revision
    const pct = ((b.total_usd_minor - a.total_usd_minor) / a.total_usd_minor) * 100
    const changes: { field: string; before: string; after: string }[] = []
    if (a.amount.amount_minor !== b.amount.amount_minor) changes.push({ field: 'Amount', before: `${a.amount.currency} ${a.amount.amount_minor}`, after: `${b.amount.currency} ${b.amount.amount_minor}` })
    if (a.term_months !== b.term_months) changes.push({ field: 'Term', before: `${a.term_months} months`, after: `${b.term_months} months` })
    if (a.total_usd_minor !== b.total_usd_minor) changes.push({ field: 'Total commitment (USD)', before: String(a.total_usd_minor), after: String(b.total_usd_minor) })
    return done<T.RevisionDiff>({ from: a, to: b, delta_pct: pct, classification: pct === 0 ? 'unchanged' : pct < 0 ? 'decrease' : pct <= 10 ? 'within_tolerance' : 'above_tolerance', changes })
  },
  addComment: (id, body) => { const d = find(id); const c: T.Comment = { id: uid('c0c1', ++seq), author: ref(current()), body, created_at: iso(0) }; d.comments.push(c); log('comment.added', current(), d); return done(c) },
  uploadAttachment: (id, file, kind) => { const d = find(id); const a: T.Attachment = { id: uid('a772', ++seq), request_id: id, kind, filename: file.name, content_type: file.type, size_bytes: file.size, extraction_status: 'done', created_at: iso(0) }; d.attachments.push(a); return done(a) },
  extract: (file) => done<T.Extraction>({ model: 'claude-sonnet-5-5', confidence: 0.93, fields: { supplier: { value: /dell/i.test(file.name) ? 'Dell Technologies' : 'Datadog Inc', confidence: 0.97 }, amount: { value: money(3_500_000_000, 'CDF'), confidence: 0.94 }, term_months: { value: 12, confidence: 0.81 } }, line_items: [{ description: 'Infrastructure monitoring, 40 hosts', quantity: 40, unit_minor: 87_500_000, total_minor: 3_500_000_000, confidence: 0.9 }] }, 700),

  approvals: (state = 'waiting_for_me') => {
    const me = current()
    const cards: T.ApprovalCard[] = []
    for (const { d } of rows) {
      if (!visible(d, me)) continue
      const st = d.steps.find((s) => s.status === 'pending' && !s.superseded && (s.approver.id === me.id || delegatedTo(s.approver.id, me.id)))
      if (state === 'waiting_for_me' && st && d.requester.id !== me.id) {
        const onBehalf = st.approver.id !== me.id ? st.approver : null
        const hold = d.total_usd_minor >= (policies.find((p) => p.active)!.config.hold_to_confirm_usd_minor ?? 500000)!
        cards.push({ step: st, request: withPerms(d, me), sentence: `${d.requester.display_name} asks for USD ${Math.round(d.total_usd_minor / 100).toLocaleString('en-US')} for ${d.title}${d.project ? ', ' + d.project.name : ''}`, consequence: d.consequence, recommendation: d.recommendation!, requires_hold: hold, on_behalf_of: onBehalf, age_hours: Math.round((NOW - new Date(d.submitted_at ?? d.created_at).getTime()) / 3600_000), can_act: true })
      }
      if (state === 'decided') {
        const s2 = d.steps.find((s) => (s.status === 'approved' || s.status === 'rejected') && s.decided_by?.id === me.id)
        if (s2) cards.push({ step: s2, request: withPerms(d, me), sentence: d.title, consequence: d.consequence, recommendation: d.recommendation!, requires_hold: false, on_behalf_of: s2.on_behalf_of ?? null, age_hours: 0, can_act: false })
      }
    }
    cards.sort((a, b) => (b.age_hours ?? 0) - (a.age_hours ?? 0))
    return done(cards)
  },
  approve: (stepId, body, meta) => once(meta, () => {
    const me = current()
    const d = rows.map((r) => r.d).find((x) => x.steps.some((s) => s.id === stepId))
    if (!d) throw err(404, 'not_found', 'Step not found')
    guardVersion(d, meta)
    if (body.revision_hash && body.revision_hash !== d.revision.content_hash) throw err(412, 'stale_revision', 'The amount changed after you opened this request. Reload to see the current version.')
    const st = d.steps.find((s) => s.id === stepId)!
    if (st.status !== 'pending') throw err(409, 'not_pending', 'This step is no longer waiting')
    if (d.requester.id === me.id) throw err(403, 'self_approval', 'You cannot approve your own request')
    const viaDelegate = st.approver.id !== me.id
    if (viaDelegate && !delegatedTo(st.approver.id, me.id)) throw err(403, 'forbidden', 'You are not an approver for this step')
    st.status = 'approved'; st.decided_at = iso(0); st.decided_by = ref(me); st.comment = body.comment ?? null
    if (viaDelegate) st.on_behalf_of = st.approver
    d.version += 1
    advance(d)
    log('step.approved', me, d, { step: st.kind }, viaDelegate ? byId(st.approver.id) : null)
    return withPerms(d, me)
  }),
  reject: (stepId, body, meta) => once(meta, () => {
    const me = current()
    if (!body.reason || body.reason.trim().length < 3) throw err(422, 'reason_required', 'A reason is required to reject')
    const d = rows.map((r) => r.d).find((x) => x.steps.some((s) => s.id === stepId))
    if (!d) throw err(404, 'not_found', 'Step not found')
    const st = d.steps.find((s) => s.id === stepId)!
    st.status = 'rejected'; st.decided_at = iso(0); st.decided_by = ref(me); st.decision_reason = body.reason
    d.status = body.request_changes ? 'changes_requested' : 'rejected'; d.version += 1
    log('step.rejected', me, d, { reason: body.reason })
    return withPerms(d, me)
  }),
  actionLink: async (token) => { const cards = await mockApi.approvals('waiting_for_me'); const c = cards[0]; if (!c) throw err(410, 'link_expired', 'This link is no longer valid'); void token; return c },

  delegations: () => done(delegations),
  createDelegation: (input, meta) => once(meta, () => {
    const me = current()
    const from = input.delegator_id ?? me.id
    if (!(allowed[from] ?? []).includes(input.delegate_id)) throw err(422, 'delegate_not_allowed', 'This person is not on the allowed delegate list for that approver')
    const dl: T.Delegation = { id: uid('de1e', ++seq), delegator: ref(byId(from)), delegate: ref(byId(input.delegate_id)), starts_at: input.starts_at, ends_at: input.ends_at, reason: input.reason ?? '', state: new Date(input.starts_at).getTime() <= NOW ? 'active' : 'scheduled' }
    delegations = [dl, ...delegations]
    return dl
  }),
  revokeDelegation: (id) => { delegations = delegations.map((d) => (d.id === id ? { ...d, state: 'revoked' as const } : d)); return done(undefined) },
  delegationAllowed: () => done(Object.entries(allowed).flatMap(([a, ds]) => ds.map((b) => ({ delegator_id: a, delegate_id: b })))),
  putDelegationAllowed: () => done(undefined),

  financeQueue: (stage) => {
    const list = rows.map((r) => r.d).filter((d) => ['approved', 'invoiced', 'paid'].includes(d.status) && (!stage || stage === 'unpaid' ? d.status !== 'paid' : d.status === stage))
    const sum = (st: string) => rows.filter((r) => r.d.status === st).reduce((a, r) => a + r.d.total_usd_minor, 0)
    const cnt = (st: string) => rows.filter((r) => r.d.status === st).length
    return done<T.FinanceQueue>({
      counts: { approved: cnt('approved'), invoiced: cnt('invoiced'), paid: cnt('paid') },
      totals_usd_minor: { approved: sum('approved'), invoiced: sum('invoiced'), paid: sum('paid') },
      ageing: [{ bucket: '0-7d', count: 3, usd_minor: 2100000 }, { bucket: '8-30d', count: 4, usd_minor: 4850000 }, { bucket: '31-60d', count: 1, usd_minor: 620000 }, { bucket: '60d+', count: 1, usd_minor: 310000 }],
      rows: list.map(summarize),
    })
  },
  acknowledge: (id, meta) => once(meta, () => { const d = find(id); const st = d.steps.find((s) => s.kind === 'finance_ack' && s.status === 'pending'); if (st) { st.status = 'approved'; st.decided_by = ref(current()); st.decided_at = iso(0) } d.version += 1; d.status = 'approved'; log('revision.acknowledged', current(), d); return withPerms(d) }),
  pay: (id, body, meta) => once(meta, () => {
    const me = current(); const d = find(id)
    if (d.requester.id === me.id) throw err(403, 'self_payment', 'The payer cannot be the requester')
    ;(d.payments ??= []).push({ id: uid('9a1d', ++seq), invoice_ref: body.invoice_ref, invoice_amount: body.paid_amount, paid_amount: body.paid_amount, paid_usd_minor: d.total_usd_minor, paid_at: iso(0), recorded_by: ref(me), created_at: iso(0) })
    d.status = 'paid'; d.version += 1; log('payment.recorded', me, d, { invoice_ref: body.invoice_ref })
    return withPerms(d, me)
  }),
  uploadInvoice: (file) => done<T.InvoiceUpload>({ attachment: { id: uid('a771', 1), kind: 'invoice', filename: file.name, content_type: file.type, size_bytes: file.size, extraction_status: 'done', created_at: iso(0), extraction: { confidence: 0.91, fields: { supplier: { value: 'Weir Minerals', confidence: 0.96 }, amount: { value: money(620000, 'USD'), confidence: 0.93 }, invoice_number: { value: 'WM-44120', confidence: 0.9 } } } }, matches: matchesFor() }, 900),
  decideMatch: (_a, requestId, decision) => { const d = find(requestId); if (decision === 'confirm') d.status = 'invoiced'; return done(withPerms(d)) },

  dashboard: (q) => {
    const me = current(); const vis = rows.map((r) => r.d).filter((d) => visible(d, me))
    const group = q?.group_by ?? 'department'
    const keyOf = (d: T.RequestDetail): [string, string] => {
      const u = byId(d.requester.id)
      if (group === 'department') return [u.department_id ?? '', u.department_name ?? '']
      if (group === 'category') return [d.category.id ?? '', d.category.name]
      if (group === 'site') return [d.site_id ?? '', SITES.find((s) => s.id === d.site_id)?.name ?? '']
      if (group === 'trip') return d.project?.kind === 'trip' ? [d.project.id, d.project.name] : ['', '']
      return d.project?.kind === 'project' ? [d.project.id, d.project.name] : ['', '']
    }
    const map = new Map<string, T.DashboardSummary['breakdown'][number]>()
    for (const d of vis) {
      const [key, label] = keyOf(d); if (!key) continue
      const row = map.get(key) ?? { key, label, total_usd_minor: 0, approved_usd_minor: 0, count: 0, filter: { [group === 'department' ? 'department' : group === 'trip' ? 'project' : group]: key } }
      row.total_usd_minor += d.total_usd_minor; if (['approved', 'invoiced', 'paid'].includes(d.status)) row.approved_usd_minor = (row.approved_usd_minor ?? 0) + d.total_usd_minor; row.count += 1
      map.set(key, row)
    }
    const sum = (f: (d: T.RequestDetail) => boolean) => vis.filter(f).reduce((a, d) => a + d.total_usd_minor, 0)
    const out: T.DashboardSummary = {
      totals: { pending_usd_minor: sum((d) => d.status === 'in_review'), approved_usd_minor: sum((d) => ['approved', 'invoiced', 'paid'].includes(d.status)), paid_usd_minor: sum((d) => d.status === 'paid'), request_count: vis.length, median_hours_to_approve: 21.5, overdue_count: 2 },
      series: ['2026-07', '2026-08', '2026-09', '2026-10', '2026-11', '2026-12'].map((m, i) => ({ month: `${m}-01`, approved_usd_minor: [4100000, 5200000, 4800000, 7400000, 6900000, 8600000][i]!, paid_usd_minor: [3600000, 4100000, 4700000, 5300000, 6200000, 5900000][i]!, submitted_usd_minor: [5000000, 5600000, 5300000, 8100000, 7700000, 9400000][i]! })),
      breakdown: [...map.values()].sort((a, b) => b.total_usd_minor - a.total_usd_minor),
      aria_summary: `Spend by ${group}: ${[...map.values()].slice(0, 3).map((r) => r.label).join(', ')} lead.`,
    }
    return done(out)
  },
  brief: () => { const me = current(); const n = rows.filter((r) => r.d.steps.some((s) => s.status === 'pending' && !s.superseded && (s.approver.id === me.id || delegatedTo(s.approver.id, me.id)))).length
    return done<T.Brief>({ sentence: `Good morning, ${me.display_name.split(' ')[0]}. ${n === 0 ? 'Nothing needs you.' : `${n} request${n > 1 ? 's' : ''} need${n > 1 ? '' : 's'} you, the oldest for 2 days.`} USD 41,200 approved this week.`, counts: { waiting_for_me: n, my_open: rows.filter((r) => r.d.requester.id === me.id && ['in_review', 'draft'].includes(r.d.status)).length, approved_this_week_usd_minor: 4120000, overdue: n ? 1 : 0 } }) },
  spendMap: () => {
    const vis = rows.map((r) => r.d)
    const totals = (code: string) => vis.filter((d) => SITES.find((s) => s.id === d.site_id)?.code === code)
    return done<T.SpendMap>({
      sites: SITES.map((s) => ({ site: s, total_usd_minor: totals(s.code).reduce((a, d) => a + d.total_usd_minor, 0), request_count: totals(s.code).length, pending_count: totals(s.code).filter((d) => d.status === 'in_review').length })),
      points: PROJECTS.map((p) => ({ project: p, site_id: p.site_id! })),
      links: PROJECTS.map((p) => ({ from_site_id: SITES[0]!.id, to_site_id: p.site_id!, usd_minor: p.committed_usd_minor ?? 0, label: p.name })).filter((l) => l.to_site_id !== SITES[0]!.id),
    })
  },
  projects: (kind) => done(PROJECTS.filter((p) => !kind || p.kind === kind)),
  project: (id) => { const p = PROJECTS.find((x) => x.id === id)!; return done({ ...p, requests: rows.filter((r) => r.d.project?.id === id).map((r) => summarize(r.d)) }) },
  createProject: (input) => { const p: T.Project = { id: uid('b001', ++seq), kind: input.kind, code: input.code, name: input.name, budget_usd_minor: input.budget_usd_minor ?? null, committed_usd_minor: 0, approved_usd_minor: 0, paid_usd_minor: 0, status: 'active', owner_id: current().id, site_id: input.site_id ?? current().site_id }; PROJECTS.push(p); return done(p) },

  policies: () => done(policies),
  createPolicy: (input) => { policies = policies.map((p) => ({ ...p, active: false })); const p: T.Policy = { version: policies.length + 1, effective_from: iso(0), created_by_name: current().display_name, note: input.note, config: input.config, active: true }; policies = [p, ...policies]; return done(p) },
  replaceCategories: (rowsIn) => { CATEGORIES.splice(0, CATEGORIES.length, ...rowsIn.map((c, i) => ({ ...c, id: c.id ?? uid('ca01', 50 + i) }))); return done(CATEGORIES) },
  updateUser: (id, patch) => { const u = byId(id); if (patch.roles) u.roles = patch.roles; if (patch.active !== undefined) u.active = patch.active; return done(u) },
  notificationSettings: () => done({ teams_webhook_url: 'https://orvane.webhook.office.com/webhookb2/demo', email_from: 'preflight@orvane.example', smtp_enabled: true, last_teams_payload: { type: 'AdaptiveCard', version: '1.5', body: [{ type: 'TextBlock', text: 'Daniel Reyes asks for USD 12,000 for Starlink backhaul, 36 months. Waiting for you.', wrap: true }], actions: [{ type: 'Action.OpenUrl', title: 'Review', url: 'https://preflight.atrix.dev/approvals' }] } } as unknown as T.NotificationSettings),
  putNotificationSettings: (s) => done(s),
  scimStatus: () => done<T.ScimStatus>({ base_url: '/scim/v2', users_total: 121, last_sync_at: iso(-3), recent: [{ ts: iso(-3), operation: 'POST', resource: 'Users', result: 'created', external_id: 'entra-8841' }, { ts: iso(-3), operation: 'PATCH', resource: 'Users', result: 'deactivated, 2 approvals handed to manager', external_id: 'entra-7120' }, { ts: iso(-27), operation: 'PUT', resource: 'Groups', result: 'updated', external_id: 'entra-grp-ops' }] }),
  deadLetters: () => done<T.DeadLetter[]>([{ id: uid('dead', 1), consumer: 'notifier', event_id: uid('e000', 1), event_type: 'RequestSubmitted', error: 'smtp: connection refused (mailpit:1025)', attempts: 5, created_at: iso(-6) }]),
  replayDeadLetter: () => done(undefined),
  rebuildProjections: () => done(undefined),

  notifications: () => done<T.Notification[]>([]),
  markRead: () => done(undefined),

  audit: (q) => { let list = [...audit].reverse(); if (q?.request_id) list = list.filter((e) => e.request_id === q.request_id); if (q?.action) list = list.filter((e) => e.action.includes(q.action!)); return done({ items: list.slice(0, q?.limit ?? 100), next: null }) },
  verifyAudit: () => done({ ok: !tampered, checked: audit.length, first_bad_seq: tampered ? 7 : null, head_hash: audit[audit.length - 1]?.hash ?? '' }, 300),
  auditCsvUrl: () => 'data:text/csv;charset=utf-8,seq,ts,actor,action,request',

  cancel: (id, reason, meta) => once(meta, () => { const d = find(id); d.status = 'cancelled'; d.version += 1; log('request.cancelled', current(), d, { reason }); return withPerms(d) }),
  clone: (id, meta) => once(meta, () => { const d = find(id); const me = current(); const copy = structuredClone(d); copy.id = uid('4e01', ++seq); copy.number = `PF-${2600 + seq}`; copy.status = 'draft'; copy.version = 1; copy.steps = []; copy.payments = []; copy.timeline = []; copy.requester = ref(me); copy.created_at = iso(0); copy.submitted_at = null; copy.approved_revision_no = null; rows.push({ d: copy, hash: 0 }); return withPerms(copy, me) }),
  close: (id, meta) => once(meta, () => { const d = find(id); d.status = 'closed'; d.version += 1; log('request.closed', current(), d); return withPerms(d) }),
  withdrawRevision: (id, meta) => once(meta, () => { const d = find(id); if (d.revisions.length > 1) { d.revisions.pop(); d.revision = d.revisions[d.revisions.length - 1]!; d.amount = d.revision.amount; d.total_usd_minor = d.revision.total_usd_minor } d.steps = d.steps.filter((s) => !s.superseded).filter((s) => s.kind !== 'finance_ack'); d.steps.forEach((s) => { s.superseded = false }); d.status = 'approved'; d.version += 1; return withPerms(d) }),
  receipts: (id) => { const d = find(id); return done(d.steps.filter((s) => !s.superseded).map((s, i) => ({ user_id: s.approver.id, name: s.approver.display_name, step_kind: s.kind, notified_at: iso(-3 - i), first_seen_at: s.status === 'waiting' ? null : iso(-2 - i), seen_count: s.status === 'waiting' ? 0 : 1 }))) },
  markSeen: () => done(undefined),
  approval: async (stepId) => { const cards = await mockApi.approvals('waiting_for_me'); const c = cards.find((x) => x.step.id === stepId) ?? cards[0]; if (!c) throw err(404, 'not_found', 'Approval not found'); return c },
  openApproval: (stepId) => { const d = rows.map((r) => r.d).find((x) => x.steps.some((s) => s.id === stepId)); if (!d) throw err(404, 'not_found', 'Step not found'); return done(withPerms(d)) },
  delegationCandidates: () => done((allowed[current().id] ?? []).map((i) => ref(byId(i)))),
  recordInvoice: (id, body, meta) => once(meta, () => { const d = find(id); d.status = 'invoiced'; d.version += 1; log('invoice.recorded', current(), d, { invoice_ref: body.invoice_ref }); return withPerms(d) }),
  putFxRate: (r) => { FX[r.currency] = Number(r.usd_per_unit); return done(r) },
  adminNotifications: () => done([{ id: 'n1', channel: 'email', kind: 'approval.assigned', subject: 'Starlink backhaul waits for you', status: 'sent', recipient_name: 'Nadia Frost', request_number: 'PF-2601', created_at: iso(-50), sent_at: iso(-50) }, { id: 'n2', channel: 'teams', kind: 'approval.assigned', subject: 'Starlink backhaul waits for you', status: 'sent', recipient_name: 'Nadia Frost', request_number: 'PF-2601', created_at: iso(-50), sent_at: iso(-50) }, { id: 'n3', channel: 'email', kind: 'reminder', subject: 'Reminder: Reprocessing study lab fees', status: 'failed', recipient_name: 'Nadia Frost', request_number: 'PF-2605', error: 'smtp: connection refused', created_at: iso(-3) }]),
  runRenewals: () => done({ created: 1, request: 'PF-2613' }),
  runEscalations: () => done({ reminders: 2, escalated: 1 }),
  tamperAudit: () => { tampered = true; return done({ tampered_seq: 7 }) },
  untamperAudit: () => { tampered = false; return done({ restored: true }) },
  signIn: (hint) => {
    const u = Object.values(U).find((x) => x.email === hint) ?? U.nadia!
    try { localStorage.setItem('pf-mock-user', u.email) } catch { /* ignore */ }
    window.location.href = '/'
  },
  signOut: () => {
    try { localStorage.removeItem('pf-mock-user') } catch { /* ignore */ }
    window.location.href = '/sign-in'
  },
}
void DEPTS
