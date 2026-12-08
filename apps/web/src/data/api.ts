import type {
  ActionMeta, AuditEntry, Category, Dashboard, DeadLetter, Delegation, InvoiceMatch, Money, NewRequestInput,
  Persona, PolicyVersion, Prefill, Project, RequestFilter, RequestT, Role, SessionInfo, User,
} from './types'

export interface ApiError extends Error {
  status: number
  code: string
}

export function apiError(status: number, code: string, message: string): ApiError {
  const e = new Error(message) as ApiError
  e.status = status
  e.code = code
  return e
}

export interface Api {
  mode: 'mock' | 'live'
  session(): Promise<SessionInfo | null>
  personas(): Promise<Persona[]>
  signInAs(userId: string): Promise<void>
  signOut(): Promise<void>
  users(): Promise<User[]>
  categories(): Promise<Category[]>
  projects(): Promise<Project[]>
  requests(filter?: RequestFilter): Promise<RequestT[]>
  request(id: string): Promise<RequestT>
  createRequest(input: NewRequestInput, meta: ActionMeta): Promise<RequestT>
  approve(id: string, meta: ActionMeta): Promise<RequestT>
  reject(id: string, reason: string, meta: ActionMeta): Promise<RequestT>
  withdraw(id: string, meta: ActionMeta): Promise<RequestT>
  comment(id: string, body: string, meta: ActionMeta): Promise<RequestT>
  revise(id: string, input: { amount: Money; termMonths: number; note: string }, meta: ActionMeta): Promise<RequestT>
  financeAck(id: string, meta: ActionMeta): Promise<RequestT>
  markPaid(id: string, reference: string, meta: ActionMeta): Promise<RequestT>
  attachInvoice(id: string, name: string, meta: ActionMeta): Promise<InvoiceMatch>
  invoiceMatches(): Promise<InvoiceMatch[]>
  confirmMatch(id: string, meta: ActionMeta): Promise<void>
  prefill(file: { name: string; size: number }): Promise<Prefill | null>
  fxRate(currency: string): Promise<number>
  dashboard(): Promise<Dashboard>
  delegations(): Promise<Delegation[]>
  allowedDelegates(userId: string): Promise<User[]>
  createDelegation(input: { toId: string; start: string; end: string; fromId?: string }, meta: ActionMeta): Promise<Delegation>
  revokeDelegation(id: string, meta: ActionMeta): Promise<void>
  policies(): Promise<PolicyVersion[]>
  publishPolicy(input: Omit<PolicyVersion, 'version' | 'active' | 'activeFrom'>, meta: ActionMeta): Promise<PolicyVersion>
  saveCategory(c: Category, meta: ActionMeta): Promise<Category>
  saveProject(p: Partial<Project> & { name: string; kind: 'project' | 'trip' }, meta: ActionMeta): Promise<Project>
  setUserRoles(id: string, roles: Role[], meta: ActionMeta): Promise<User>
  scimStatus(): Promise<{ lastSync: string; users: number; groups: number; joiners: number; leavers: number; handedOver: number }>
  notificationSettings(): Promise<{ emailEnabled: boolean; teamsEnabled: boolean; teamsWebhook: string; reminderHours: number; escalationHours: number; lastTeamsPayload: string }>
  saveNotificationSettings(s: { emailEnabled: boolean; teamsEnabled: boolean; teamsWebhook: string; reminderHours: number; escalationHours: number }, meta: ActionMeta): Promise<void>
  deadLetters(): Promise<DeadLetter[]>
  replayDeadLetter(id: string, meta: ActionMeta): Promise<void>
  audit(q?: string): Promise<AuditEntry[]>
  verifyAudit(): Promise<{ ok: boolean; checked: number; brokenAt?: number }>
  auditCsvUrl(): string
}
