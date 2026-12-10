import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate, useParams } from '@tanstack/react-router'
import { ArrowRight, Check, FileText, Flag, Paperclip, Send, ShieldAlert } from 'lucide-react'
import { motion } from 'motion/react'
import { useEffect, useMemo, useState } from 'react'
import { api } from '@/api'
import { invalidateWork, problemText, useAction, useMe, useRequest } from '@/api/hooks'
import type { ApprovalCard, RequestDetail, Revision } from '@/api/types'
import { ApprovalRail } from '@/components/rail'
import { Button } from '@/components/ui/button'
import { Amount, Avatar, Badge, EmptyState, NumBadge, RowsSkeleton, StatusBadge } from '@/components/ui/data'
import { Field, Input, Textarea } from '@/components/ui/form'
import { Dialog } from '@/components/ui/overlay'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { toast } from '@/components/ui/toast'
import { cn } from '@/lib/cn'
import { newKey } from '@/lib/idempotency'
import { useI18n } from '@/lib/i18n'
import { formatNumber, formatUsd, fromMinor, toMinor } from '@/lib/money'
import { useShortcuts } from '@/lib/shortcuts'
import { ago, formatDate, formatDateTime, formatMonth } from '@/lib/time'
import { ConsequenceLine, RecommendationLine, RejectSheet, useApproveFlow } from './decision'
import { ProjectChip } from './parts'

const actionText: Record<string, string> = {
  'request.created': 'created the request', 'request.submitted': 'submitted for approval', 'step.approved': 'approved a step', 'step.rejected': 'rejected', 'revision.created': 'recorded a revision',
  'revision.acknowledged': 'acknowledged the revision', 'request.follow_up_started': 'started a new request to replace this one', 'request.replaced': 'replaced this request', 'payment.recorded': 'recorded the payment', 'comment.added': 'commented', 'request.withdrawn': 'withdrew the request',
}

export default function Detail() {
  const { id } = useParams({ from: '/app/requests/$id' })
  const { data: d, isLoading, error } = useRequest(id)
  if (isLoading) return <div className="p-8"><RowsSkeleton rows={6} /></div>
  if (error || !d) return <EmptyState title="Request not available" body="It does not exist, or you do not have access to it." action={<Button asChild variant="secondary"><Link to="/requests">Back to requests</Link></Button>} />
  return <DetailView d={d} />
}

function DetailView({ d }: { d: RequestDetail }) {
  const { locale, t } = useI18n()
  const { data: me } = useMe()
  const flow = useApproveFlow()
  const qc = useQueryClient()
  const [reject, setReject] = useState(false)
  const [revise, setRevise] = useState(false)
  const [pay, setPay] = useState(false)
  const stepId = d.permissions.can_approve_step_id
  const pendingStep = d.steps.find((s) => s.id === stepId)
  const card = useMemo<ApprovalCard | null>(() => (stepId && pendingStep ? { step: pendingStep, request: d, sentence: d.title, consequence: d.consequence, recommendation: d.recommendation ?? { verdict: 'within_policy', checks: [] }, requires_hold: d.total_usd_minor >= (me?.policy.hold_to_confirm_usd_minor ?? 500000), can_act: true } : null), [stepId, pendingStep, d, me])
  const [cancel, setCancel] = useState(false)
  const [edit, setEdit] = useState(false)
  const [invoice, setInvoice] = useState(false)
  const nav = useNavigate()
  useEffect(() => { if (stepId) void api.openApproval(stepId).then((r) => qc.setQueryData(['request', d.id], r)).catch(() => undefined) }, [stepId]) // eslint-disable-line react-hooks/exhaustive-deps
  const clone = useAction(async (_: void, key) => api.clone(d.id, { key }), { onSuccess: (r) => { toast({ kind: 'ok', title: `Draft ${r.number} created from ${d.number}` }); void nav({ to: '/requests/$id', params: { id: r.id } }) }, onError: (e) => toast({ kind: 'error', title: 'Could not copy', body: problemText(e) }) })
  const followUp = useAction(async (_: void, key) => api.followUp(d.id, { key }), { onSuccess: (r) => { toast({ kind: 'ok', title: `Draft ${r.number} created`, body: `It replaces ${d.number} once approved.` }); void nav({ to: '/requests/$id', params: { id: r.id } }) }, onError: (e) => toast({ kind: 'error', title: 'Could not start it', body: problemText(e) }) })
  const submitDraft = useAction(async (_: void, key) => api.submit(d.id, { key, version: d.version }), { onSuccess: (r) => toast({ kind: 'ok', title: `${r.number} submitted`, body: 'Your approvers have been notified.' }), onError: (e) => toast({ kind: 'error', title: 'Could not submit', body: problemText(e) }) })
  const close = useAction(async (_: void, key) => api.close(d.id, { key, version: d.version }), { onSuccess: () => toast({ kind: 'ok', title: 'Request closed' }), onError: (e) => toast({ kind: 'error', title: 'Could not close', body: problemText(e) }) })
  const withdraw = useAction(async (_: void, key) => api.withdraw(d.id, 'Withdrawn by requester', { key, version: d.version }), { onSuccess: () => toast({ title: 'Request withdrawn' }), onError: (e) => toast({ kind: 'error', title: 'Could not withdraw', body: problemText(e) }) })
  useShortcuts({ a: () => card && flow.start(card), r: () => card && setReject(true) }, !!card && !reject)
  const total = d.total_usd_minor
  const locked = d.approved_revision_no ? d.revisions.find((r) => r.rev_no === d.approved_revision_no) : undefined
  return (
    <div>
      <header className="border-b border-line px-5 pb-6 pt-6 md:px-8">
        <div className="flex flex-wrap items-center gap-3 text-[13px] text-muted">
          <Link to="/requests" className="hover:text-ink">Requests</Link><span>/</span><span className="num">{d.number}</span>
          <span data-testid="request-status" data-status={d.status}><StatusBadge status={d.status} /></span>
          {d.split_flag && <Badge tone="warn" icon={<Flag size={11} />}>Possible split purchase</Badge>}
          {d.after_the_fact && <Badge tone="warn" icon={<ShieldAlert size={11} />}>After the fact</Badge>}
          {d.recurring && <Badge tone="accent">Recurring, renews {d.renewal_date ? formatDate(d.renewal_date, locale) : ''}</Badge>}
        </div>
        <div className="mt-4 flex flex-wrap items-end justify-between gap-6">
          <div className="min-w-0 max-w-2xl">
            <motion.h1 layoutId={`title-${d.id}`} layout="position" className="text-[26px] md:text-[30px]">{d.title}</motion.h1>
            <p className="mt-2 flex flex-wrap items-center gap-2 text-[14px] text-muted">
              <Avatar name={d.requester.display_name} size={22} /> {d.requester.display_name} <span>·</span> {d.vendor} <span>·</span> {ago(d.submitted_at ?? d.created_at)} <ProjectChip project={d.project} />
            </p>
          </div>
          <motion.div layoutId={`amt-${d.id}`} layout="position" className="text-end">
            <Amount money={d.amount} usd={total} showUsd size="xl" className="items-end" />
            <p className="num mt-1 text-[12.5px] text-muted">{d.revision.term_months > 1 ? `Total commitment USD ${formatUsd(total)} over ${d.revision.term_months} months` : d.policy_version ? `Policy version ${d.policy_version}` : 'Not submitted yet'}{d.revision.term_months > 1 && d.policy_version ? ` · policy v${d.policy_version}` : ''}</p>
            {d.amount.currency !== 'USD' && <p className="num text-[12px] text-muted" data-testid="fx-rates">{d.revision.fx_month ? `${formatMonth(d.revision.fx_month, locale)} month-end rate` : 'Rate at submission'} {d.revision.fx_rate} USD per {d.amount.currency}{d.revision.approval_fx_fallback ? ', no month-end rate on the approval day, so the submission rate stands' : approvalRate(d) ? `, at approval ${approvalRate(d)}` : ''}</p>}
          </motion.div>
        </div>
      </header>

      {d.status === 'changes_requested' && (
        <div className="flex flex-wrap items-center gap-3 border-b border-line bg-warn-wash px-5 py-3 text-warn md:px-8" role="status" data-testid="changes-banner">
          <span className="text-[14px]">Changes requested{changeReason(d) ? `: "${changeReason(d)}"` : '.'}</span>
          {d.permissions.can_edit && <Button size="sm" className="ms-auto" onClick={() => setEdit(true)}>Edit and resubmit</Button>}
        </div>
      )}
      {card && (
        <div className="border-b border-line bg-accent-wash px-5 py-4 md:px-8" role="region" aria-label="Your decision">
          <div className="flex flex-wrap items-center gap-4">
            <div className="min-w-0 basis-full space-y-1.5 md:basis-0 md:flex-1">
              <p className="text-[14px] font-medium">{t('ui.waitingForYou')}{pendingStep?.approver.id !== me?.user.id ? `, covering for ${pendingStep?.approver.display_name}` : ''}</p>
              <RecommendationLine card={card} />
              <ConsequenceLine text={d.consequence} className="bg-surface" />
            </div>
            <div className="grid w-full grid-cols-2 gap-2 md:flex md:w-auto">
              <Button size="lg" onClick={() => flow.start(card)}><Check size={16} strokeWidth={2} />{t('action.approve')} <kbd className="num rounded-[2px] bg-on-accent/15 px-1 text-[11px] max-md:hidden">A</kbd></Button>
              <Button size="lg" variant="secondary" onClick={() => setReject(true)}>{t('ui.reject')} <kbd className="num rounded-[2px] border border-line px-1 text-[11px] max-md:hidden">R</kbd></Button>
            </div>
          </div>
        </div>
      )}
      {d.permissions.cover_blocked_reason && !card && (
        <div className="border-b border-line bg-warn-wash px-5 py-3 text-[14px] text-warn md:px-8" role="status" data-testid="cover-blocked">{d.permissions.cover_blocked_reason}</div>
      )}
      {(d.replaces || d.replaced_by) && (
        <div className="border-b border-line bg-surface-2 px-5 py-3 text-[14px] md:px-8" data-testid="replacement-link">
          {d.replaces ? <>Replaces <Link to="/requests/$id" params={{ id: String(d.replaces.id) }} className="num text-accent">{String(d.replaces.number)}</Link> once approved.</> : null}
          {d.replaced_by ? <>{d.status === 'cancelled' ? 'Replaced by ' : 'A higher figure is being approved as '}<Link to="/requests/$id" params={{ id: String(d.replaced_by.id) }} className="num text-accent">{String(d.replaced_by.number)}</Link>.</> : null}
        </div>
      )}

      <div className="grid lg:grid-cols-[1fr_22rem] lg:divide-x lg:divide-line rtl:lg:divide-x-reverse">
        <div className="min-w-0">
          <Tabs defaultValue="overview" className="px-5 pt-1 md:px-8">
            <TabsList label="Request sections">
              <TabsTrigger value="overview">{t('ui.overview')}</TabsTrigger>
              <TabsTrigger value="revisions" count={d.revisions.length}>{t('ui.revisions')}</TabsTrigger>
              <TabsTrigger value="comments" count={d.comments.length}>{t('ui.comments')}</TabsTrigger>
              <TabsTrigger value="audit" count={d.timeline.length}>{t('ui.audit')}</TabsTrigger>
            </TabsList>
            <TabsContent value="overview" className="py-6"><Overview d={d} locked={locked} /></TabsContent>
            <TabsContent value="revisions" className="py-6"><Revisions d={d} /></TabsContent>
            <TabsContent value="comments" className="py-6"><Comments d={d} /></TabsContent>
            <TabsContent value="audit" className="py-6"><Timeline d={d} /></TabsContent>
          </Tabs>
        </div>
        <aside className="px-5 py-6 md:px-8 lg:px-6" aria-label="Approval progress">
          <h2 className="mb-4 flex items-center gap-2 text-[15px]"><NumBadge n={d.steps.filter((s) => !s.superseded).filter((s) => s.status === 'approved' || s.status === 'skipped').length} />{t('ui.approvalRail')}</h2>
          <ApprovalRail detail={d} />
          <Receipts id={d.id} />
          <div className="mt-6 flex flex-col gap-2 border-t border-line pt-5">
            {d.permissions.can_revise && <Button variant="secondary" onClick={() => setRevise(true)}>Record a lower amount</Button>}
            {d.permissions.can_follow_up && <Button variant="secondary" loading={followUp.isPending} onClick={() => followUp.run()} data-testid="follow-up">Price went up: new request</Button>}
            {d.permissions.can_pay && <Button onClick={() => setPay(true)} data-testid="mark-paid">Mark as paid</Button>}
            {d.permissions.can_edit && <Button variant="secondary" onClick={() => setEdit(true)} data-testid="edit-draft">{d.status === 'changes_requested' ? 'Edit and resubmit' : 'Edit draft'}</Button>}
            {d.permissions.can_submit && <Button loading={submitDraft.isPending} onClick={() => submitDraft.run()} data-testid="submit-draft">Submit for approval</Button>}
            {d.permissions.can_record_invoice && d.status === 'approved' && <Button variant="secondary" onClick={() => setInvoice(true)} data-testid="record-invoice">Record invoice received</Button>}
            {d.permissions.can_close && <Button variant="secondary" loading={close.isPending} onClick={() => close.run()}>Close request</Button>}
            {d.permissions.can_cancel && <Button variant="ghost" onClick={() => setCancel(true)} data-testid="cancel-request">Cancel request</Button>}
            {d.permissions.can_withdraw && <Button variant="ghost" loading={withdraw.isPending} onClick={() => withdraw.run()}>Withdraw request</Button>}
            {['rejected', 'withdrawn', 'cancelled', 'paid', 'closed'].includes(d.status) && d.requester.id === me?.user.id && <Button variant="ghost" loading={clone.isPending} onClick={() => clone.run()} data-testid="clone-request">Raise again as a new draft</Button>}
            <Button asChild variant="ghost"><Link to="/requests" search={{ project: d.project?.id }}>{d.project ? `More on ${d.project.name}` : 'Back to requests'} <ArrowRight size={14} className="flip-rtl" /></Link></Button>
          </div>
        </aside>
      </div>
      <RejectSheet card={card} open={reject} onOpenChange={setReject} />
      {flow.dialog}
      <ReviseDialog d={d} open={revise} onOpenChange={setRevise} locked={locked} />
      <EditDialog d={d} open={edit} onOpenChange={setEdit} />
      <CancelDialog d={d} open={cancel} onOpenChange={setCancel} />
      <InvoiceDialog d={d} open={invoice} onOpenChange={setInvoice} />
      <PayDialog d={d} open={pay} onOpenChange={setPay} onPaid={() => void invalidateWork(qc)} />
    </div>
  )
}

function Overview({ d, locked }: { d: RequestDetail; locked?: Revision }) {
  const q = d.attachments.find((a) => a.kind === 'quote')
  const rows: [string, React.ReactNode][] = [
    ['Category', d.category.name], ['Project or trip', d.project?.name ?? 'None'], ['Supplier', d.vendor || 'Not given'],
    ['Term', `${d.revision.term_months} month${d.revision.term_months === 1 ? '' : 's'}${d.revision.amount_is_per_month ? ', price per month' : ''}`],
    ['Quote', q ? <span className="inline-flex items-center gap-1.5"><Paperclip size={13} />{q.filename}</span> : d.revision.no_quote_reason ? `No quote: ${d.revision.no_quote_reason}` : 'None'],
    ['Policy version', d.policy_version ? `v${d.policy_version}, recorded at submission` : 'Set when submitted'],
  ]
  return (
    <div className="space-y-6">
      {d.description && <p className="max-w-2xl text-[15px] text-ink-2">{d.description}</p>}
      {locked && <p className="rounded-sm border border-line-strong bg-surface-2 px-3 py-2 text-[13px]">Approved amount is locked: <span className="num">{locked.amount.currency} {formatNumber(locked.amount.amount_minor, locked.amount.currency)}</span> (revision {locked.rev_no}). A lower figure can be recorded; anything higher needs a new request.</p>}
      <dl className="max-w-2xl divide-y divide-line border-y border-line">
        {rows.map(([k, v]) => <div key={k} className="grid grid-cols-[9rem_1fr] gap-4 py-2.5 text-[14px]"><dt className="text-muted">{k}</dt><dd>{v}</dd></div>)}
      </dl>
      {d.attachments.length > 0 && (
        <div className="max-w-2xl" data-testid="attachments">
          <h3 className="mb-2">Attachments</h3>
          <ul className="divide-y divide-line border-y border-line">
            {d.attachments.map((a) => {
              const x = a.extraction
              const f = x?.fields
              return (
                <li key={a.id} className="space-y-1.5 py-3 text-[14px]">
                  <p className="flex flex-wrap items-center gap-2"><Paperclip size={14} strokeWidth={1.5} className="text-muted" /><a href={`/api/v1/attachments/${a.id}/content`} target="_blank" rel="noreferrer" className="font-medium">{a.filename}</a><Badge tone="neutral">{a.kind}</Badge><span className="num text-[12px] text-muted">{Math.max(1, Math.round(a.size_bytes / 1024))} KB</span></p>
                  {x && f && (
                    <p className="ps-6 text-[13px] text-ink-2">
                      <span className="text-muted">Read by the AI{x.demo ? ' (demo reader)' : ''}, confidence {Math.round((x.confidence ?? 0) * 100)}%: </span>
                      {f.supplier?.value ? <span>{f.supplier.value}</span> : null}
                      {f.amount?.value ? <span className="num">, {f.amount.value.currency} {formatNumber(f.amount.value.amount_minor, f.amount.value.currency)}</span> : null}
                      {f.invoice_number?.value ? <span className="num">, no. {f.invoice_number.value}</span> : null}
                      {x.needs_review ? <span className="ms-2 text-warn">Needs a person to check it.</span> : null}
                      {f.amount?.value && f.amount.value.currency === d.amount.currency && f.amount.value.amount_minor !== d.amount.amount_minor && a.kind === 'quote' ? <span className="ms-2 text-warn">Differs from the request amount.</span> : null}
                    </p>
                  )}
                  {x?.flags && x.flags.length > 0 && <ul className="ps-6 text-[12.5px] text-warn">{x.flags.map((fl) => <li key={fl.code + (fl.field ?? '')}>{fl.message}</li>)}</ul>}
                </li>
              )
            })}
          </ul>
        </div>
      )}
      {d.recommendation && d.recommendation.checks && d.recommendation.checks.length > 0 && (
        <div className="max-w-2xl">
          <h3 className="mb-2">Policy checks</h3>
          <ul className="space-y-1.5">{d.recommendation.checks.map((c) => <li key={c.label} className="flex items-start gap-2 text-[14px]"><span className={cn('mt-0.5 grid size-4 place-items-center rounded-[2px]', c.ok ? 'bg-ok-wash text-ok' : 'bg-warn-wash text-warn')}>{c.ok ? <Check size={11} strokeWidth={2.5} /> : '!'}</span><span>{c.label}{c.detail ? <span className="text-muted"> · {c.detail}</span> : null}</span></li>)}</ul>
        </div>
      )}
      {(d.payments?.length ?? 0) > 0 && (
        <div className="max-w-2xl"><h3 className="mb-2">Payment</h3>{d.payments!.map((p) => <p key={p.id} className="text-[14px]">Invoice <span className="num">{p.invoice_ref}</span>, paid {p.paid_at ? formatDate(p.paid_at) : ''} by {p.recorded_by?.display_name}</p>)}</div>
      )}
    </div>
  )
}

function Revisions({ d }: { d: RequestDetail }) {
  const [from, setFrom] = useState(1)
  const [to, setTo] = useState(d.revisions.length)
  const a = d.revisions.find((r) => r.rev_no === from) ?? d.revisions[0]!
  const b = d.revisions.find((r) => r.rev_no === to) ?? d.revisions[d.revisions.length - 1]!
  const pct = ((b.total_usd_minor - a.total_usd_minor) / a.total_usd_minor) * 100
  const fields: [string, (r: Revision) => string][] = [
    ['Amount', (r) => `${r.amount.currency} ${formatNumber(r.amount.amount_minor, r.amount.currency)}`],
    ['Term', (r) => `${r.term_months} months`],
    ['Total commitment', (r) => `USD ${formatUsd(r.total_usd_minor)}`],
    ['Supplier', (r) => r.vendor ?? ''],
    ['Reason', (r) => r.change_reason ?? ''],
  ]
  if (d.revisions.length < 2) return <EmptyState title="One revision" body="Every change after approval is recorded as a new revision and kept here." />
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        {[['From', from, setFrom], ['To', to, setTo]].map(([l, v, set]) => (
          <label key={l as string} className="flex items-center gap-2 text-[13px] text-muted">{l as string}
            <select value={v as number} onChange={(e) => (set as (n: number) => void)(Number(e.target.value))} className="h-9 rounded-sm border border-line-strong bg-surface px-2 text-[14px] text-ink">
              {d.revisions.map((r) => <option key={r.id} value={r.rev_no}>Revision {r.rev_no}</option>)}
            </select>
          </label>
        ))}
        {a.rev_no !== b.rev_no && <Badge tone={pct > 0 ? 'warn' : 'ok'}><span className="num">{pct >= 0 ? '+' : ''}{pct.toFixed(1)}%</span></Badge>}
        <span className="text-[13px] text-muted">{pct < 0 ? 'Decrease: recorded.' : ''}</span>
      </div>
      <div className="grid grid-cols-2 divide-x divide-line overflow-hidden rounded-md border border-line-strong bg-surface rtl:divide-x-reverse" role="table" aria-label="Revision comparison" data-testid="revisions-diff">
        {[a, b].map((r, i) => (
          <div key={r.id} role="rowgroup" className="min-w-0">
            <div className="flex items-center justify-between border-b border-line bg-surface-2 px-4 py-2 text-[12px] text-muted"><span>Revision {r.rev_no}</span><span>{formatDateTime(r.created_at)}</span></div>
            {fields.map(([label, get]) => {
              const changed = get(a) !== get(b)
              return (
                <div key={label} className={cn('border-b border-line px-4 py-2.5', changed && (i === 0 ? 'bg-bad-wash' : 'bg-ok-wash'))}>
                  <p className="text-[11.5px] text-muted">{label}</p>
                  <p className={cn('num text-[14px] break-words', changed && i === 0 && 'line-through decoration-bad/60')}>{get(r)}</p>
                </div>
              )
            })}
          </div>
        ))}
      </div>
    </div>
  )
}

function Comments({ d }: { d: RequestDetail }) {
  const [body, setBody] = useState('')
  const add = useAction(async (_: void, key) => api.addComment(d.id, body.trim(), { key }), { onSuccess: () => setBody(''), onError: (e) => toast({ kind: 'error', title: 'Could not post', body: problemText(e) }) })
  return (
    <div className="max-w-2xl space-y-5">
      {d.comments.length === 0 && <p className="text-[14px] text-muted">No comments yet. Use this thread to ask a question before deciding.</p>}
      <ul className="space-y-4">{d.comments.map((c) => <li key={c.id} className="flex gap-3"><Avatar name={c.author.display_name} /><div><p className="text-[13px]"><span className="font-medium">{c.author.display_name}</span> <span className="text-muted">{ago(c.created_at)}</span></p><p className="mt-0.5 text-[14px]">{c.body}</p></div></li>)}</ul>
      <div className="flex flex-col gap-2">
        <Textarea aria-label="Add a comment" placeholder="Add a comment" value={body} onChange={(e) => setBody(e.target.value)} onKeyDown={(e) => { if ((e.metaKey || e.ctrlKey) && e.key === 'Enter' && body.trim()) add.run() }} />
        <div className="flex items-center justify-between"><span className="text-[12px] text-muted">⌘ Enter to send</span><Button size="sm" disabled={!body.trim()} loading={add.isPending} onClick={() => add.run()}><Send size={14} />Comment</Button></div>
      </div>
    </div>
  )
}

function Timeline({ d }: { d: RequestDetail }) {
  const { data } = useQuery({ queryKey: ['audit', d.id], queryFn: () => api.audit({ request_id: d.id }), initialData: d.timeline.length ? { items: d.timeline } : undefined })
  const items = [...(data?.items ?? [])].sort((a, b) => b.seq - a.seq)
  return (
    <ol className="max-w-2xl divide-y divide-line border-y border-line" aria-label="Audit trail">
      {items.map((e) => (
        <li key={e.seq} className="flex gap-3 py-3 text-[14px]">
          <span className="num mt-0.5 w-8 shrink-0 text-[12px] text-muted">{e.seq}</span>
          <div className="min-w-0 flex-1">
            <p><span className="font-medium">{e.actor?.display_name ?? 'System'}</span>{e.on_behalf_of ? <span className="text-accent"> on behalf of {e.on_behalf_of.display_name}</span> : null} {actionText[e.action] ?? e.action}</p>
            <p className="num mt-0.5 truncate text-[11.5px] text-muted" title={`UTC ${e.ts}`}>{formatDateTime(e.ts)} Dubai · {e.hash.slice(0, 12)}</p>
          </div>
        </li>
      ))}
      {items.length === 0 && <li className="py-6 text-[14px] text-muted">No audit entries visible.</li>}
    </ol>
  )
}

function ReviseDialog({ d, open, onOpenChange, locked }: { d: RequestDetail; open: boolean; onOpenChange: (o: boolean) => void; locked?: Revision }) {
  const base = locked ?? d.revision
  const [amount, setAmount] = useState(String(fromMinor(d.amount.amount_minor, d.amount.currency)))
  const [term, setTerm] = useState(String(d.revision.term_months))
  const [reason, setReason] = useState('')
  const minor = toMinor(Number(amount) || 0, d.amount.currency)
  const perMonth = d.revision.amount_is_per_month
  const total = (m: number, months: number) => m * (perMonth ? months : 1)
  const approved = total(base.amount.amount_minor, base.term_months)
  const pct = ((total(minor, Number(term) || 0) - approved) / approved) * 100
  const higher = pct > 0 || Number(term) > base.term_months
  const outcome = higher ? 'Higher than approved. Close this and raise a new request instead.' : pct < 0 ? 'Decrease. Recorded, no approval needed.' : 'Same amount.'
  const act = useAction(async (_: void, key) => api.revise(d.id, { amount: { amount_minor: minor, currency: d.amount.currency }, amount_is_per_month: perMonth, term_months: Number(term), change_reason: reason.trim() }, { key, version: d.version }), {
    onSuccess: () => { toast({ kind: 'ok', title: 'Lower amount recorded' }); onOpenChange(false) }, onError: (e) => toast({ kind: 'error', title: 'Could not record it', body: problemText(e) }),
  })
  return (
    <Dialog open={open} onOpenChange={onOpenChange} title="Record a lower amount" description="Once approved, it is approved. Only a lower figure can be recorded here." footer={<><Button variant="secondary" onClick={() => onOpenChange(false)}>Cancel</Button><Button loading={act.isPending} disabled={higher || reason.trim().length < 3 || minor <= 0} onClick={() => act.run()}>Record</Button></>}>
      <div className="space-y-4">
        <div className="grid grid-cols-2 gap-3">
          <Field label={`Amount (${d.amount.currency}${perMonth ? ' per month' : ''})`} htmlFor="rv-amt"><Input id="rv-amt" inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} className="num" /></Field>
          <Field label="Term (months)" htmlFor="rv-term"><Input id="rv-term" inputMode="numeric" value={term} disabled={d.recurring} onChange={(e) => setTerm(e.target.value)} className="num" /></Field>
        </div>
        <Field label="Reason for the change" htmlFor="rv-reason"><Textarea id="rv-reason" value={reason} onChange={(e) => setReason(e.target.value)} placeholder="For example: the supplier gave a discount." /></Field>
        <p className={cn('rounded-sm border px-3 py-2 text-[13px]', higher ? 'border-bad/40 bg-bad-wash text-bad' : 'border-line-strong bg-surface-2')} data-testid="revise-outcome"><span className="num">{pct >= 0 ? '+' : ''}{pct.toFixed(1)}%</span> · {outcome}</p>
      </div>
    </Dialog>
  )
}

function Receipts({ id }: { id: string }) {
  const { data } = useQuery({ queryKey: ['receipts', id], queryFn: () => api.receipts(id).catch(() => []), staleTime: 15_000 })
  const { locale } = useI18n()
  if (!data || data.length === 0) return null
  return (
    <div className="mt-6 border-t border-line pt-5" data-testid="receipts">
      <h3 className="mb-2 text-[13px] text-muted">Told and seen</h3>
      <ul className="space-y-1.5 text-[13px]">
        {data.map((r) => (
          <li key={r.user_id} className="flex items-start justify-between gap-3">
            <span>{r.name}</span>
            <span className={cn('text-end', r.first_seen_at ? 'text-ok' : 'text-warn')}>{r.first_seen_at ? `Opened ${formatDateTime(r.first_seen_at, locale)}` : r.notified_at ? `Told ${ago(r.notified_at)}, not opened` : 'Not yet told'}</span>
          </li>
        ))}
      </ul>
    </div>
  )
}

/** The rate in force when the request was approved, once the API sends it (field names tried in order). */
const approvalRate = (d: RequestDetail): string | undefined => {
  const r = d as unknown as Record<string, unknown>
  const v = r.approval_fx_rate ?? r.approved_fx_rate ?? (d.revision as unknown as Record<string, unknown>).approval_fx_rate
  return typeof v === 'string' && v ? v : undefined
}

const changeReason = (d: RequestDetail): string | undefined => [...d.steps].reverse().find((s) => s.decision_reason)?.decision_reason ?? undefined

function EditDialog({ d, open, onOpenChange }: { d: RequestDetail; open: boolean; onOpenChange: (o: boolean) => void }) {
  const [title, setTitle] = useState(d.title)
  const [desc, setDesc] = useState(d.description ?? '')
  const [vendor, setVendor] = useState(d.vendor ?? '')
  const [amount, setAmount] = useState(String(fromMinor(d.amount.amount_minor, d.amount.currency)))
  const [term, setTerm] = useState(String(d.revision.term_months))
  const [file, setFile] = useState<File | null>(null)
  const [noQuote, setNoQuote] = useState(d.revision.no_quote_reason ?? '')
  const quoteId = d.revision.quote_attachment_id ?? d.attachments.find((a) => a.kind === 'quote')?.id ?? null
  const why = changeReason(d)
  const minor = toMinor(Number(amount.replace(/,/g, '')) || 0, d.amount.currency)
  const act = useAction(async (_: void, key) => {
    const attached = file ? (await api.uploadAttachment(d.id, file, 'quote')).id : quoteId
    const input = { title: title.trim(), description: desc.trim(), vendor: vendor.trim() || undefined, category_id: d.category.id!, project_id: d.project?.id ?? null, amount: { amount_minor: minor, currency: d.amount.currency }, amount_is_per_month: d.revision.amount_is_per_month, term_months: d.recurring ? 12 : Number(term) || 1, recurring: d.recurring, renewal_date: d.renewal_date ?? null, after_the_fact: d.after_the_fact, quote_attachment_id: attached, no_quote_reason: attached ? null : noQuote.trim() || null }
    const updated = await api.updateDraft(d.id, input, { key, version: d.version })
    return api.submit(d.id, { key: newKey(), version: updated.version })
  }, { onSuccess: (r) => { toast({ kind: 'ok', title: `${r.number} resubmitted`, body: 'Your approvers have been notified.' }); onOpenChange(false) }, onError: (e) => toast({ kind: 'error', title: 'Could not resubmit', body: problemText(e) }) })
  return (
    <Dialog open={open} onOpenChange={onOpenChange} title={d.status === 'changes_requested' ? 'Edit and resubmit' : 'Edit draft'} description={why ? `Changes were requested: "${why}"` : undefined} footer={<><Button variant="secondary" onClick={() => onOpenChange(false)}>Cancel</Button><Button disabled={title.trim().length < 3 || minor <= 0} loading={act.isPending} onClick={() => act.run()}>Save and submit</Button></>}>
      <div className="space-y-4">
        <Field label="Title" htmlFor="ed-title"><Input id="ed-title" value={title} onChange={(e) => setTitle(e.target.value)} /></Field>
        <Field label="Supplier" htmlFor="ed-vendor"><Input id="ed-vendor" value={vendor} onChange={(e) => setVendor(e.target.value)} /></Field>
        <div className="grid grid-cols-2 gap-3">
          <Field label={`Amount (${d.amount.currency}${d.revision.amount_is_per_month ? ' per month' : ''})`} htmlFor="ed-amt"><Input id="ed-amt" inputMode="decimal" className="num" value={amount} onChange={(e) => setAmount(e.target.value)} /></Field>
          <Field label="Term (months)" htmlFor="ed-term"><Input id="ed-term" inputMode="numeric" className="num" value={d.recurring ? '12' : term} disabled={d.recurring} onChange={(e) => setTerm(e.target.value)} /></Field>
        </div>
        <Field label="What is it for?" htmlFor="ed-desc"><Textarea id="ed-desc" value={desc} onChange={(e) => setDesc(e.target.value)} /></Field>
        <Field label={quoteId ? 'Replace the quote (optional)' : 'Quote'} htmlFor="ed-quote"><input id="ed-quote" type="file" accept="application/pdf,image/*" onChange={(e) => setFile(e.target.files?.[0] ?? null)} className="block w-full text-[13px]" /></Field>
        {!quoteId && !file && <Field label="No quote? Say why" htmlFor="ed-noquote"><Input id="ed-noquote" data-testid="edit-no-quote" value={noQuote} onChange={(e) => setNoQuote(e.target.value)} /></Field>}
      </div>
    </Dialog>
  )
}

function CancelDialog({ d, open, onOpenChange }: { d: RequestDetail; open: boolean; onOpenChange: (o: boolean) => void }) {
  const [reason, setReason] = useState('')
  const act = useAction(async (_: void, key) => api.cancel(d.id, reason.trim(), { key, version: d.version }), { onSuccess: () => { toast({ title: `${d.number} cancelled` }); onOpenChange(false) }, onError: (e) => toast({ kind: 'error', title: 'Could not cancel', body: problemText(e) }) })
  return (
    <Dialog open={open} onOpenChange={onOpenChange} title="Cancel this request" description="The approval stays on the record. Nothing more can be paid against it." footer={<><Button variant="secondary" onClick={() => onOpenChange(false)}>Keep it</Button><Button variant="danger" disabled={reason.trim().length < 3} loading={act.isPending} onClick={() => act.run()}>Cancel request</Button></>}>
      <Field label="Reason" htmlFor="cancel-reason"><Textarea id="cancel-reason" value={reason} onChange={(e) => setReason(e.target.value)} placeholder="Why is it no longer needed?" /></Field>
    </Dialog>
  )
}

function InvoiceDialog({ d, open, onOpenChange }: { d: RequestDetail; open: boolean; onOpenChange: (o: boolean) => void }) {
  const [ref, setRef] = useState('')
  const [amt, setAmt] = useState(String(fromMinor(d.amount.amount_minor, d.amount.currency)))
  const minor = toMinor(Number(amt.replace(/,/g, '')) || 0, d.amount.currency)
  const act = useAction(async (_: void, key) => api.recordInvoice(d.id, { invoice_ref: ref.trim(), invoice_amount: { amount_minor: minor, currency: d.amount.currency } }, { key, version: d.version }), { onSuccess: () => { toast({ kind: 'ok', title: 'Invoice recorded' }); onOpenChange(false) }, onError: (e) => toast({ kind: 'error', title: 'Could not record', body: problemText(e) }) })
  return (
    <Dialog open={open} onOpenChange={onOpenChange} title="Record invoice received" description="Moves the request from approved to invoiced. Payment is recorded separately." footer={<><Button variant="secondary" onClick={() => onOpenChange(false)}>Cancel</Button><Button disabled={!ref.trim() || minor <= 0} loading={act.isPending} onClick={() => act.run()}>Record invoice</Button></>}>
      <div className="grid grid-cols-2 gap-3">
        <Field label="Invoice reference" htmlFor="inv-ref"><Input id="inv-ref" value={ref} onChange={(e) => setRef(e.target.value)} /></Field>
        <Field label={`Invoice amount (${d.amount.currency})`} htmlFor="inv-amt"><Input id="inv-amt" inputMode="decimal" className="num" value={amt} onChange={(e) => setAmt(e.target.value)} /></Field>
      </div>
    </Dialog>
  )
}

function PayDialog({ d, open, onOpenChange, onPaid }: { d: RequestDetail; open: boolean; onOpenChange: (o: boolean) => void; onPaid: () => void }) {
  const [ref, setRef] = useState('')
  const [paid, setPaid] = useState(String(fromMinor(d.amount.amount_minor, d.amount.currency)))
  const paidMinor = toMinor(Number(paid.replace(/,/g, '')) || 0, d.amount.currency)
  const act = useAction(async (_: void, key) => api.pay(d.id, { invoice_ref: ref.trim(), paid_amount: { amount_minor: paidMinor, currency: d.amount.currency } }, { key, version: d.version }), {
    onSuccess: () => { toast({ kind: 'ok', title: `Payment recorded for ${d.number}` }); onOpenChange(false); onPaid() }, onError: (e) => toast({ kind: 'error', title: 'Could not record payment', body: problemText(e) }),
  })
  return (
    <Dialog open={open} onOpenChange={onOpenChange} title="Mark as paid" description="Record the supplier invoice reference. The payer cannot be the requester." footer={<><Button variant="secondary" onClick={() => onOpenChange(false)}>Cancel</Button><Button disabled={!ref.trim() || paidMinor <= 0} loading={act.isPending} onClick={() => act.run()} data-testid="mark-paid-confirm">Record payment</Button></>}>
      <Field label="Invoice reference" htmlFor="pay-ref"><Input id="pay-ref" data-testid="invoice-ref" value={ref} onChange={(e) => setRef(e.target.value)} placeholder="For example INV-2026-0412" autoFocus /></Field>
      <Field label={`Amount paid (${d.amount.currency})`} htmlFor="pay-amt" className="mt-3" hint={paidMinor !== d.amount.amount_minor ? `Differs from the approved ${d.amount.currency} ${formatNumber(d.amount.amount_minor, d.amount.currency)}. The difference is recorded.` : `Approved amount, paid to ${d.vendor}.`}><Input id="pay-amt" inputMode="decimal" className="num" value={paid} onChange={(e) => setPaid(e.target.value)} /></Field>
    </Dialog>
  )
}

export { FileText }
