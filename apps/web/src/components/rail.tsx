import { Check, CornerDownRight, Minus, X } from 'lucide-react'
import { motion, useReducedMotion } from 'motion/react'
import { cn } from '@/lib/cn'
import { formatDateTime } from '@/lib/time'
import { useI18n } from '@/lib/i18n'
import type { RequestDetail, RequestStatus, RequestSummary, Step } from '@/api/types'

export const stepLabel: Record<Step['kind'], string> = {
  line_manager: 'Line manager', dept_head: 'Department head', it: 'IT review', coo: 'COO', finance_ack: 'Finance acknowledgement',
}

function Node({ status }: { status: Step['status'] | 'requested' | 'paid-wait' | 'paid' }) {
  const base = 'grid size-6 shrink-0 place-items-center rounded-[3px] border text-[12px]'
  switch (status) {
    case 'approved':
    case 'requested':
    case 'paid':
      return <span className={cn(base, 'border-accent bg-accent text-on-accent')}><Check size={13} strokeWidth={2} /></span>
    case 'pending':
      return <span className={cn(base, 'pulse border-accent bg-surface text-accent')} aria-hidden><span className="size-2 rounded-[1px] bg-accent" /></span>
    case 'rejected':
      return <span className={cn(base, 'border-bad bg-bad-wash text-bad')}><X size={13} strokeWidth={2} /></span>
    case 'skipped':
      return <span className={cn(base, 'border-dashed border-line-strong text-muted')}><CornerDownRight size={12} strokeWidth={1.5} /></span>
    case 'superseded':
      return <span className={cn(base, 'border-line text-muted opacity-60')}><Minus size={12} /></span>
    default:
      return <span className={cn(base, 'border-line-strong bg-surface-2')} />
  }
}

const verb: Record<Step['status'], string> = { waiting: 'Waiting', pending: 'Waiting for decision', approved: 'Approved', rejected: 'Rejected', skipped: 'Skipped', superseded: 'Superseded by revision' }

export function ApprovalRail({ detail, className }: { detail: Pick<RequestDetail, 'steps' | 'requester' | 'created_at' | 'status' | 'submitted_at' | 'payments'>; className?: string }) {
  const reduce = useReducedMotion()
  const { locale } = useI18n()
  const old = detail.steps.filter((s) => s.superseded || s.status === 'superseded')
  const live = detail.steps.filter((s) => !(s.superseded || s.status === 'superseded'))
  const paid = detail.status === 'paid' || detail.status === 'closed'
  const nodes = [
    { key: 'req', node: 'requested' as const, title: detail.requester.display_name, sub: 'Requested', meta: formatDateTime(detail.submitted_at ?? detail.created_at, locale), done: true },
    ...live.map((s) => ({
      key: s.id, node: s.status, title: s.approver.display_name,
      sub: `${stepLabel[s.kind]}${s.status === 'skipped' ? '' : ''}`,
      meta:
        s.status === 'skipped' ? (s.skip_reason ?? 'Skipped')
        : s.status === 'approved' || s.status === 'rejected' ? `${verb[s.status]}${s.decided_at ? ' ' + formatDateTime(s.decided_at, locale) : ''}`
        : verb[s.status],
      why: s.why,
      onBehalf: s.on_behalf_of && s.decided_by && s.decided_by.id !== s.on_behalf_of.id ? `Approved by ${s.decided_by.display_name} on behalf of ${s.on_behalf_of.display_name}` : null,
      reason: s.decision_reason,
      done: s.status === 'approved' || s.status === 'skipped',
    })),
    { key: 'pay', node: (paid ? 'paid' : 'waiting') as 'paid' | 'waiting', title: 'Finance', sub: 'Payment', meta: paid ? 'Paid' : 'After approval and invoice', done: paid },
  ]
  return (
    <div className={cn('', className)}>
      {old.length > 0 && (
        <details className="mb-3 rounded-sm border border-dashed border-line-strong px-3 py-2 text-[13px] text-muted">
          <summary className="cursor-pointer select-none">Previous round ({old.length} steps kept in the audit trail)</summary>
          <ul className="mt-2 space-y-1">
            {old.map((s) => (
              <li key={s.id} className="flex items-center gap-2 line-through decoration-line-strong">
                <Node status="superseded" /> {s.approver.display_name}, {stepLabel[s.kind]}
              </li>
            ))}
          </ul>
        </details>
      )}
      <ol className="relative" aria-label="Approval rail" data-testid="approval-rail">
        {nodes.map((n, i) => {
          const last = i === nodes.length - 1
          const next = nodes[i + 1]
          const fill = n.done && next ? 1 : 0
          return (
            <li key={n.key} className="relative flex gap-3 pb-5 last:pb-0" aria-current={n.node === 'pending' ? 'step' : undefined} data-testid={n.key === 'req' ? 'rail-origin' : n.key === 'pay' ? 'rail-payment' : 'rail-step'} data-status={n.node === 'requested' ? 'approved' : n.node}>
              <div className="relative flex w-6 shrink-0 flex-col items-center">
                <Node status={n.node} />
                {!last && (
                  <div className="absolute top-6 bottom-[-20px] w-[2px] overflow-hidden bg-line">
                    <motion.div className="h-full w-full origin-top bg-accent" initial={{ scaleY: reduce ? fill : 0 }} animate={{ scaleY: fill }} transition={reduce ? { duration: 0 } : { type: 'spring', stiffness: 120, damping: 22, delay: i * 0.08 }} />
                  </div>
                )}
              </div>
              <div className={cn('min-w-0 flex-1 -mt-0.5', n.node === 'waiting' && 'opacity-70')}>
                <div className="flex flex-wrap items-baseline gap-x-2">
                  <span className={cn('text-[14px] font-medium text-ink', n.node === 'skipped' && 'text-muted')}>{n.title}</span>
                  <span className="text-[12px] text-muted">{n.sub}</span>
                </div>
                <p className={cn('text-[12.5px]', n.node === 'rejected' ? 'text-bad' : 'text-muted')}>{n.meta}</p>
                {'why' in n && n.why && n.node !== 'skipped' && <p className="text-[12px] text-muted">{n.why}</p>}
                {'onBehalf' in n && n.onBehalf && <p className="mt-1 inline-block rounded-[3px] border border-accent-soft bg-accent-wash px-1.5 py-0.5 text-[12px] text-accent">{n.onBehalf}</p>}
                {'reason' in n && n.reason && <p className="mt-1 text-[13px] text-ink">"{n.reason}"</p>}
              </div>
            </li>
          )
        })}
      </ol>
    </div>
  )
}

/** Compact segmented progress for cards and phones: "2 of 3". */
export function RailPill({ rail, status, className }: { rail?: RequestSummary['rail']; status?: RequestStatus; className?: string }) {
  if (!rail || rail.total === 0) return null
  const done = status === 'approved' || status === 'paid' || status === 'invoiced' || status === 'closed' ? rail.total : rail.done
  return (
    <span className={cn('inline-flex items-center gap-2 text-[12px] text-muted', className)} aria-label={`${done} of ${rail.total} steps done`}>
      <span className="inline-flex gap-[3px]" aria-hidden>
        {Array.from({ length: rail.total }, (_, i) => (
          <span key={i} className={cn('h-1.5 w-5 rounded-[1px]', i < done ? 'bg-accent' : i === done ? 'bg-accent-soft' : 'bg-line')} />
        ))}
      </span>
      <span className="num">{done} of {rail.total}</span>
    </span>
  )
}
