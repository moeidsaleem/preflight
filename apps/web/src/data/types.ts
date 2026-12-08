export type Role = 'staff' | 'manager' | 'dept_head' | 'it_approver' | 'coo' | 'finance' | 'admin' | 'auditor'
export type Currency = 'USD' | 'AED' | 'CDF' | 'TZS' | 'KES' | 'ZAR'

/** Money is integer minor units plus an ISO 4217 code. Never a float. */
export interface Money {
  minor: number
  currency: Currency
}

export interface User {
  id: string
  name: string
  email: string
  title: string
  role: Role
  roles: Role[]
  department: string
  site: string
  managerId: string | null
  active: boolean
  delegateFor?: string | null
}

export interface Persona {
  user: User
  blurb: string
}

export interface Category {
  id: string
  name: string
  tag: 'project' | 'trip' | null
  itApproval: boolean
  active: boolean
}

export interface Project {
  id: string
  code: string
  name: string
  kind: 'project' | 'trip'
  budgetUsd: number
  site: string
  travellers?: number
  committedUsd: number
  approvedUsd: number
  paidUsd: number
  ownerId: string
}

export type RequestStatus =
  | 'draft'
  | 'submitted'
  | 'in_review'
  | 'changes_requested'
  | 'approved'
  | 'revision_pending'
  | 'invoiced'
  | 'paid'
  | 'closed'
  | 'rejected'
  | 'withdrawn'
  | 'cancelled'

export type StepState = 'pending' | 'approved' | 'rejected' | 'skipped' | 'delegated' | 'escalated'
export type StepKind = 'manager' | 'it' | 'dept_head' | 'coo' | 'finance'

export interface Step {
  id: string
  kind: StepKind
  approverId: string
  state: StepState
  decidedAt?: string
  actorId?: string
  onBehalfOfId?: string
  reason?: string
  skippedReason?: string
  active: boolean
  round: number
}

export interface Revision {
  id: string
  n: number
  amount: Money
  amountUsd: number
  totalTermUsd: number
  supplier: string
  note: string
  at: string
  byId: string
  hash: string
  deltaPct?: number
  outcome?: 'finance_ack' | 'reapproval' | 'decrease' | 'initial'
}

export interface Comment {
  id: string
  authorId: string
  body: string
  at: string
}

export interface RequestT {
  id: string
  ref: string
  title: string
  description: string
  requesterId: string
  onBehalfOfId?: string
  category: string
  projectId: string | null
  supplier: string
  amount: Money
  amountUsd: number
  fxRate: number
  termMonths: number
  totalTermUsd: number
  recurring: boolean
  renewalDate?: string
  quote: { name: string; size: number } | null
  noQuoteReason?: string
  sensitive: boolean
  status: RequestStatus
  version: number
  policyVersion: number
  steps: Step[]
  revisions: Revision[]
  comments: Comment[]
  flags: string[]
  paid?: { reference: string; at: string; byId: string; amount: Money }
  invoice?: { name: string; reference: string; amountMatch: boolean }
  financeAckPending?: boolean
  createdAt: string
  updatedAt: string
  dueAt?: string
  consequence?: string
}

export interface AuditEntry {
  id: string
  seq: number
  at: string
  actorId: string
  onBehalfOfId?: string
  action: string
  subject: string
  detail: string
  hash: string
  prevHash: string
}

export interface PolicyVersion {
  version: number
  activeFrom: string
  cooThresholdUsd: number
  travelThresholdUsd: number
  tolerancePct: number
  slaHours: number
  splitWindowDays: number
  note: string
  active: boolean
}

export interface Delegation {
  id: string
  fromId: string
  toId: string
  start: string
  end: string
  active: boolean
}

export interface SpendRow {
  key: string
  label: string
  approvedUsd: number
  pendingUsd: number
  paidUsd: number
  count: number
}

export interface Dashboard {
  totals: { approvedUsd: number; pendingUsd: number; paidUsd: number; unpaidUsd: number; requests: number }
  byDepartment: SpendRow[]
  byProject: SpendRow[]
  byTrip: SpendRow[]
  byCategory: SpendRow[]
  bySite: SpendRow[]
  trend: { month: string; approvedUsd: number; paidUsd: number }[]
  map: MapNode[]
}

export interface MapNode {
  id: string
  label: string
  kind: 'hq' | 'site' | 'project' | 'trip'
  lat: number
  lon: number
  usd: number
  parent?: string
}

export interface InvoiceMatch {
  requestId: string
  ref: string
  supplier: string
  invoiceAmount: Money
  confidence: number
  matched: boolean
  note: string
}

export interface DeadLetter {
  id: string
  subject: string
  consumer: string
  error: string
  at: string
  attempts: number
}

export interface Prefill {
  amount: Money
  supplier: string
  confidence: { amount: number; supplier: number; currency: number }
  lineItems: { label: string; amount: number }[]
  termMonths?: number
}

export interface ActionMeta {
  key: string
  version?: number
}

export interface SessionInfo {
  user: User
  roles: Role[]
}

export interface RequestFilter {
  scope?: 'mine' | 'team' | 'all' | 'waiting'
  status?: RequestStatus | 'open'
  q?: string
  projectId?: string
}

export interface NewRequestInput {
  title: string
  description: string
  category: string
  projectId: string | null
  supplier: string
  amount: Money
  termMonths: number
  recurring: boolean
  renewalDate?: string
  quote: { name: string; size: number } | null
  noQuoteReason?: string
  sensitive: boolean
  onBehalfOfId?: string
}
