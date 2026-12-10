import { Link } from '@tanstack/react-router'
import { Check, ChevronLeft, ChevronRight, FileText } from 'lucide-react'
import { AnimatePresence, motion, useReducedMotion, type PanInfo } from 'motion/react'
import { useMemo, useState } from 'react'
import { useIsMobile } from '@/lib/media'
import { useApprovals } from '@/api/hooks'
import type { ApprovalCard } from '@/api/types'
import { RailPill } from '@/components/rail'
import { Button } from '@/components/ui/button'
import { Amount, Avatar, PageHeader, RowsSkeleton } from '@/components/ui/data'
import { useShortcuts } from '@/lib/shortcuts'
import { useI18n } from '@/lib/i18n'
import { cn } from '@/lib/cn'
import { ConsequenceLine, RecommendationLine, RejectSheet, SlideToApprove, useApprove, useApproveFlow, useQueuedStepIds } from './decision'
import { ProjectChip } from './parts'

export default function Inbox() {
  const { t } = useI18n()
  const { data, isLoading } = useApprovals('waiting_for_me')
  const queued = useQueuedStepIds()
  const cards = useMemo(() => (data ?? []).filter((c) => !queued.has(c.step.id)), [data, queued])
  const mobile = useIsMobile()
  return (
    <div className="min-h-[calc(100dvh-3.5rem)]">
      <PageHeader eyebrow={`${cards.length} waiting`} title={t('inbox.title')} sub="Slide a card to approve it, hold the slider above the limit, or reject with a reason. On a computer, A approves, R rejects, J and K move." />
      {isLoading ? <RowsSkeleton rows={4} /> : cards.length === 0 ? <AllClear /> : mobile ? <Deck cards={cards} /> : <MasterDetail cards={cards} />}
    </div>
  )
}

export function AllClear() {
  const { t } = useI18n()
  const reduce = useReducedMotion()
  return (
    <div className="grid place-items-center px-6 py-20 text-center" data-testid="all-clear">
      <motion.svg width="84" height="84" viewBox="0 0 84 84" fill="none" initial="h" animate="v" aria-hidden>
        <rect x="1.5" y="1.5" width="81" height="81" rx="3" stroke="var(--line-strong)" />
        <motion.rect x="22" y="22" width="40" height="40" rx="3" fill="var(--accent)" variants={{ h: { scale: reduce ? 1 : 0.6, opacity: reduce ? 1 : 0 }, v: { scale: 1, opacity: 1 } }} transition={{ type: 'spring', stiffness: 260, damping: 18 }} style={{ transformOrigin: '42px 42px' }} />
        <motion.path d="M32 43l7 7 14-15" stroke="var(--on-accent)" strokeWidth="3" strokeLinecap="square" variants={{ h: { pathLength: reduce ? 1 : 0 }, v: { pathLength: 1 } }} transition={{ delay: 0.1, duration: 0.28 }} />
      </motion.svg>
      <h2 className="mt-6 text-[28px] tracking-[-0.03em]">{t('inbox.allclear')}</h2>
      <p className="mt-2 max-w-sm text-[14px] text-muted">{t('inbox.allclear.body')}</p>
      <Button asChild variant="secondary" className="mt-6"><Link to="/requests">See all requests</Link></Button>
    </div>
  )
}

function CardBody({ card, compact }: { card: ApprovalCard; compact?: boolean }) {
  const r = card.request
  return (
    <div className="flex flex-col gap-4" data-testid="approval-card">
      <div className="flex items-start justify-between gap-3">
        <div className="flex min-w-0 items-center gap-2.5"><Avatar name={r.requester.display_name} size={32} /><div className="min-w-0"><p className="truncate text-[14px] font-medium">{r.requester.display_name}</p><p className="num text-[12px] text-muted">{r.number}{card.on_behalf_of ? ` · on behalf of ${card.on_behalf_of.display_name}` : ''}</p></div></div>
        <RailPill rail={r.rail} status={r.status} />
      </div>
      <div>
        <Amount money={r.amount} usd={r.total_usd_minor} showUsd size={compact ? 'lg' : 'xl'} className="items-start" />
        {r.revision.term_months > 1 && <p className="num mt-1 text-[12.5px] text-muted">USD {Math.round(r.total_usd_minor / 100).toLocaleString('en-US')} over {r.revision.term_months} months</p>}
      </div>
      <div>
        <h2 className="text-[16px] leading-snug">{r.title}</h2>
        <div className="mt-2 flex flex-wrap items-center gap-2"><ProjectChip project={r.project} /><span className="text-[12.5px] text-muted">{r.vendor}</span></div>
      </div>
      <RecommendationLine card={card} />
      {card.blocked_reason && <p role="status" data-testid="cover-blocked" className="rounded-sm border border-warn/40 bg-warn-wash px-3 py-2 text-[13px] text-warn">{card.blocked_reason}</p>}
      {r.attachments?.[0] && <p className="flex items-center gap-2 text-[13px] text-ink-2"><FileText size={14} strokeWidth={1.5} /> <span className="truncate">{r.attachments[0].filename}</span></p>}
      <ConsequenceLine text={card.consequence} />
      <p className="text-[12px] text-muted">{card.age_hours ? `Waiting ${Math.round(card.age_hours)} h` : 'Just arrived'}</p>
    </div>
  )
}

function Deck({ cards }: { cards: ApprovalCard[] }) {
  const { t } = useI18n()
  const [i, setI] = useState(0)
  const [rejecting, setRejecting] = useState<ApprovalCard | null>(null)
  const approve = useApprove()
  const reduce = useReducedMotion()
  const idx = Math.min(i, cards.length - 1)
  const card = cards[idx]!
  const go = (d: number) => setI((v) => Math.max(0, Math.min(cards.length - 1, v + d)))
  const onDragEnd = (_: unknown, info: PanInfo) => { if (Math.abs(info.offset.x) > 80) go(info.offset.x < 0 ? 1 : -1) }
  return (
    <div className="px-4 pb-6 pt-4" role="region" aria-roledescription="carousel" aria-label="Approvals deck">
      <div className="mb-3 flex items-center justify-between text-[13px] text-muted">
        <span className="num" aria-live="polite">{idx + 1} of {cards.length}</span>
        <div className="flex gap-1">
          <button aria-label="Previous approval" className="grid size-11 place-items-center rounded-sm border border-line-strong bg-surface disabled:opacity-40" disabled={idx === 0} onClick={() => go(-1)}><ChevronLeft size={16} className="flip-rtl" /></button>
          <button aria-label="Next approval" className="grid size-11 place-items-center rounded-sm border border-line-strong bg-surface disabled:opacity-40" disabled={idx >= cards.length - 1} onClick={() => go(1)}><ChevronRight size={16} className="flip-rtl" /></button>
        </div>
      </div>
      <div className="relative">
        {cards.length > idx + 1 && <div className="absolute inset-x-3 -bottom-2 h-6 rounded-md border border-line bg-surface-2" aria-hidden />}
        <AnimatePresence mode="popLayout" initial={false}>
          <motion.div
            key={card.step.id}
            role="group"
            aria-roledescription="slide"
            aria-label={`${idx + 1} of ${cards.length}: ${card.request.title}`}
            className="relative rounded-md border border-line-strong bg-surface p-5"
            drag="x"
            dragConstraints={{ left: 0, right: 0 }}
            dragElastic={0.4}
            onDragEnd={onDragEnd}
            initial={reduce ? { opacity: 0 } : { opacity: 0, x: 40 }}
            animate={{ opacity: 1, x: 0 }}
            exit={reduce ? { opacity: 0 } : { opacity: 0, x: -60 }}
            transition={{ type: 'spring', stiffness: 380, damping: 34 }}
          >
            <CardBody card={card} compact />
            <div className="mt-5 flex flex-col gap-2.5">
              <SlideToApprove key={card.step.id} disabled={card.can_act === false} requiresHold={card.requires_hold} onComplete={() => { approve(card, { hold: card.requires_hold }) }} />
              <div className="grid grid-cols-2 gap-2.5">
                <Button variant="secondary" onClick={() => setRejecting(card)} className="h-11" data-testid="reject-button">{t('ui.reject')}</Button>
                <Button asChild variant="secondary" className="h-11"><Link to="/requests/$id" params={{ id: card.request.id }}>{t('ui.details')}</Link></Button>
              </div>
            </div>
          </motion.div>
        </AnimatePresence>
      </div>
      <RejectSheet card={rejecting} open={!!rejecting} onOpenChange={(o) => !o && setRejecting(null)} />
    </div>
  )
}

function MasterDetail({ cards }: { cards: ApprovalCard[] }) {
  const [sel, setSel] = useState(cards[0]?.step.id)
  const [rejecting, setRejecting] = useState<ApprovalCard | null>(null)
  const flow = useApproveFlow()
  const current = cards.find((c) => c.step.id === sel) ?? cards[0]!
  const idx = cards.findIndex((c) => c.step.id === current.step.id)
  useShortcuts({
    j: () => setSel(cards[Math.min(cards.length - 1, idx + 1)]!.step.id),
    k: () => setSel(cards[Math.max(0, idx - 1)]!.step.id),
    a: () => flow.start(current),
    r: () => setRejecting(current),
  }, !rejecting)
  return (
    <div className="grid min-h-[60dvh] grid-cols-[minmax(20rem,26rem)_1fr] divide-x divide-line rtl:divide-x-reverse">
      <ul className="scroll-y" aria-label="Waiting approvals">
        {cards.map((c) => (
          <li key={c.step.id}>
            <button onClick={() => setSel(c.step.id)} aria-current={c.step.id === current.step.id} className={cn('flex w-full flex-col gap-1.5 border-b border-line px-6 py-4 text-start transition-colors hover:bg-accent-wash', c.step.id === current.step.id && 'bg-accent-wash shadow-[inset_3px_0_0_var(--accent)] rtl:shadow-[inset_-3px_0_0_var(--accent)]')}>
              <span className="flex items-center justify-between gap-3"><motion.span layoutId={`title-${c.request.id}`} layout="position" className="truncate text-[14px] font-medium">{c.request.title}</motion.span><motion.span layoutId={`amt-${c.request.id}`} layout="position"><Amount money={c.request.amount} size="sm" /></motion.span></span>
              <span className="flex items-center justify-between gap-2 text-[12.5px] text-muted"><span className="truncate">{c.request.requester.display_name} · <span className="num">{c.request.number}</span></span><RailPill rail={c.request.rail} status={c.request.status} /></span>
            </button>
          </li>
        ))}
      </ul>
      <section className="p-8" aria-label="Request to decide">
        <AnimatePresence mode="wait" initial={false}>
          <motion.div key={current.step.id} initial={{ opacity: 0, y: 6 }} animate={{ opacity: 1, y: 0 }} exit={{ opacity: 0 }} transition={{ duration: 0.15 }} className="max-w-2xl">
            <CardBody card={current} />
            <div className="mt-6 flex flex-wrap items-center gap-3 border-t border-line pt-5">
              <Button size="lg" disabled={current.can_act === false} onClick={() => flow.start(current)} data-testid="approve-button"><Check size={16} strokeWidth={2} />Approve <kbd className="num rounded-[2px] bg-on-accent/15 px-1 text-[11px]">A</kbd></Button>
              <Button size="lg" variant="secondary" disabled={current.can_act === false} onClick={() => setRejecting(current)} data-testid="reject-button">Reject <kbd className="num rounded-[2px] border border-line px-1 text-[11px]">R</kbd></Button>
              <Button asChild size="lg" variant="ghost"><Link to="/requests/$id" params={{ id: current.request.id }}>Open request</Link></Button>
              {current.requires_hold && <span className="text-[12.5px] text-muted">Above the threshold: Approve asks you to confirm.</span>}
            </div>
          </motion.div>
        </AnimatePresence>
      </section>
      <RejectSheet card={rejecting} open={!!rejecting} onOpenChange={(o) => !o && setRejecting(null)} />
      {flow.dialog}
    </div>
  )
}
