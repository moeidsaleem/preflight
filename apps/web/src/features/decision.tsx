import { useQueryClient } from '@tanstack/react-query'
import { Check, ChevronsRight, Undo2 } from 'lucide-react'
import { animate, motion, useMotionValue, useReducedMotion, useTransform } from 'motion/react'
import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from 'react'
import { api } from '@/api'
import { invalidateWork, problemText, useAction } from '@/api/hooks'
import type { ApprovalCard } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/form'
import { Dialog, Sheet } from '@/components/ui/overlay'
import { toast } from '@/components/ui/toast'
import { cn } from '@/lib/cn'
import { newKey } from '@/lib/idempotency'
import { useI18n } from '@/lib/i18n'
import { dequeue, enqueue, flushQueue, readQueue, subscribeQueue } from '@/lib/offline'
import { formatUsd } from '@/lib/money'

export const UNDO_MS = 5000

/** Step ids with a decision queued (undo window or offline). Lists hide these immediately. */
export function useQueuedStepIds(): Set<string> {
  const snap = useSyncExternalStore(subscribeQueue, () => readQueue().map((q) => q.stepId).join(','), () => '')
  return new Set(snap ? snap.split(',') : [])
}

/**
 * Approve with a 5 second undo. The decision is persisted to the offline queue first, so it survives a
 * reload or a dropped connection, and is sent with its own idempotency key once the undo window closes.
 */
export function useApprove() {
  const qc = useQueryClient()
  return useCallback((card: ApprovalCard, opts: { hold?: boolean } = {}) => {
    const req = card.request
    const key = newKey()
    enqueue({ kind: 'approve', stepId: card.step.id, key, version: req.version, revisionHash: req.revision.content_hash, label: req.number, confirmHold: opts.hold, sendAt: Date.now() + UNDO_MS })
    const id = toast({
      kind: 'ok', testId: 'undo-toast', title: `Approved ${req.number}`, body: `${req.title}`, duration: UNDO_MS,
      action: { label: 'Undo', onClick: () => { dequeue(key); void invalidateWork(qc); toast({ title: 'Approval withdrawn', duration: 2500 }) } },
    })
    window.setTimeout(() => {
      void flushQueue(qc).then(() => undefined).catch(() => undefined)
    }, UNDO_MS + 50)
    return id
  }, [qc])
}

const PRESETS = [
  { id: 'need_quote', label: 'Need a quote' },
  { id: 'wrong_project', label: 'Wrong project' },
  { id: 'not_now', label: 'Not now' },
  { id: 'over_budget', label: 'Over budget' },
  { id: 'other', label: 'Other' },
] as const

export function RejectSheet({ card, open, onOpenChange, onDone }: { card: ApprovalCard | null; open: boolean; onOpenChange: (o: boolean) => void; onDone?: () => void }) {
  const [preset, setPreset] = useState<string>('')
  const [reason, setReason] = useState('')
  const [changes, setChanges] = useState(false)
  const act = useAction(
    async (v: { stepId: string; version: number }, key) => api.reject(v.stepId, { reason: reason.trim(), preset: preset || undefined, request_changes: changes }, { key, version: v.version }),
    { onSuccess: () => { toast({ title: 'Rejected, requester notified', kind: 'ok' }); onOpenChange(false); setReason(''); setPreset(''); onDone?.() }, onError: (e) => toast({ kind: 'error', title: 'Could not reject', body: problemText(e) }) },
  )
  const valid = reason.trim().length >= 3
  const [tried, setTried] = useState(false)
  useEffect(() => { if (!open) setTried(false) }, [open])
  return (
    <Sheet
      open={open}
      onOpenChange={onOpenChange}
      side="bottom"
      title={card ? `Reject ${card.request.number}` : 'Reject'}
      description="A reason is required. The requester sees it."
      footer={<>
        <Button variant="secondary" onClick={() => onOpenChange(false)}>Cancel</Button>
        <Button variant="danger" loading={act.isPending} data-testid="reject-confirm" onClick={() => { if (!valid) { setTried(true); return } if (card) act.run({ stepId: card.step.id, version: card.request.version }) }}>{changes ? 'Send back for changes' : 'Reject request'}</Button>
      </>}
    >
      <div className="space-y-4">
        <div role="group" aria-label="Quick reasons" className="flex flex-wrap gap-2">
          {PRESETS.map((p) => (
            <button key={p.id} type="button" aria-pressed={preset === p.id} onClick={() => { setPreset(p.id); if (p.id !== 'other' && !reason.trim()) setReason(p.label) ; else if (p.id !== 'other') setReason(p.label) }} className={cn('h-9 rounded-sm border px-3 text-[13px] max-md:h-11', preset === p.id ? 'border-accent bg-accent-wash text-accent' : 'border-line-strong bg-surface hover:bg-surface-2')}>{p.label}</button>
          ))}
        </div>
        <div>
          <label htmlFor="reject-reason" className="mb-1.5 block text-[12px] font-medium text-ink-2">Reason</label>
          <Textarea id="reject-reason" data-testid="reject-reason" value={reason} onChange={(e) => setReason(e.target.value)} placeholder="Say why, in a sentence." aria-required aria-invalid={tried && !valid} aria-describedby={tried && !valid ? 'reject-reason-err' : undefined} rows={3} />
          {tried && !valid && <p id="reject-reason-err" role="alert" className="mt-1.5 text-[12px] text-bad" data-testid="reject-reason-error">A reason is required to reject.</p>}
        </div>
        <label className="flex items-center gap-2 text-[14px]"><input type="checkbox" checked={changes} onChange={(e) => setChanges(e.target.checked)} className="size-4 accent-[var(--accent)]" />Send back for changes instead of a final rejection</label>
      </div>
    </Sheet>
  )
}

/** Labelled slide track. Pointer drag, keyboard (arrows, Enter, End) and a real button elsewhere give the same result. */
export function SlideToApprove({ onComplete, requiresHold, label, disabled, busyText }: { onComplete: () => void; requiresHold?: boolean; label?: string; disabled?: boolean; busyText?: string }) {
  const { dir, t } = useI18n()
  const rtl = dir === 'rtl'
  const reduce = useReducedMotion()
  const track = useRef<HTMLDivElement>(null)
  const x = useMotionValue(0)
  const [max, setMax] = useState(240)
  const [progress, setProgress] = useState(0)
  const [holding, setHolding] = useState(0)
  const [done, setDone] = useState(false)
  const holdTimer = useRef<number | null>(null)
  const THUMB = 48
  useEffect(() => {
    const el = track.current
    if (!el) return
    const measure = () => setMax(Math.max(40, el.clientWidth - THUMB - 4))
    measure()
    const ro = new ResizeObserver(measure)
    ro.observe(el)
    return () => ro.disconnect()
  }, [])
  const fill = useTransform(x, (v) => Math.abs(v) + THUMB)
  const complete = useCallback(() => {
    setDone(true)
    navigator.vibrate?.(18)
    onComplete()
  }, [onComplete])
  const clearHold = () => { if (holdTimer.current) { cancelAnimationFrame(holdTimer.current); holdTimer.current = null }; setHolding(0) }
  const startHold = () => {
    const t0 = performance.now()
    const tick = (now: number) => {
      const p = Math.min(1, (now - t0) / 900)
      setHolding(p)
      if (p >= 1) { holdTimer.current = null; complete(); return }
      holdTimer.current = requestAnimationFrame(tick)
    }
    holdTimer.current = requestAnimationFrame(tick)
  }
  useEffect(() => () => clearHold(), [])
  const text = done ? (busyText ?? 'Approved') : requiresHold ? (holding > 0 ? 'Keep holding' : t('slide.hold')) : (label ?? t('slide.label'))
  return (
    <div ref={track} className={cn('relative h-14 overflow-hidden rounded-sm border bg-surface-2', disabled ? 'opacity-50' : 'border-line-strong')} data-testid="slide-track" data-direction={rtl ? 'rtl' : 'ltr'}>
      <motion.div className={cn('absolute inset-y-0 bg-accent-wash', rtl ? 'end-0' : 'start-0')} style={{ width: fill }} aria-hidden />
      <span className="pointer-events-none absolute inset-0 grid place-items-center text-[14px] font-medium text-ink-2" aria-hidden>{text}</span>
      <motion.div
        role="slider"
        data-testid="slide-approve"
        tabIndex={disabled ? -1 : 0}
        aria-label={requiresHold ? 'Slide to the end and hold to approve' : 'Slide to approve'}
        aria-orientation="horizontal"
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={Math.round(progress * 100)}
        aria-valuetext={done ? 'Approved' : `${Math.round(progress * 100)} percent`}
        aria-disabled={disabled}
        className={cn('absolute top-0.5 grid h-[52px] w-12 cursor-grab touch-none place-items-center rounded-[3px] bg-accent text-on-accent active:cursor-grabbing', rtl ? 'end-0.5' : 'start-0.5')}
        style={{ x }}
        drag={disabled || done ? false : 'x'}
        dragConstraints={rtl ? { left: -max, right: 0 } : { left: 0, right: max }}
        dragElastic={0.02}
        dragMomentum={false}
        onDrag={() => {
          const p = Math.min(1, Math.abs(x.get()) / max)
          setProgress(p)
          if (p >= 0.97) { if (requiresHold) { if (!holdTimer.current) startHold() } }
          else if (holdTimer.current) clearHold()
        }}
        onDragEnd={() => {
          const p = Math.abs(x.get()) / max
          if (holdTimer.current) { clearHold() }
          if (!requiresHold && p >= 0.85 && !done) { void animate(x, rtl ? -max : max, { duration: reduce ? 0 : 0.12 }); complete(); return }
          void animate(x, 0, reduce ? { duration: 0 } : { type: 'spring', stiffness: 500, damping: 36 })
          setProgress(0)
        }}
        onKeyDown={(e) => {
          if (disabled || done) return
          const fwd = rtl ? 'ArrowLeft' : 'ArrowRight'
          if (e.key === fwd || e.key === 'End') { e.preventDefault(); const nx = Math.min(1, progress + (e.key === 'End' ? 1 : 0.34)); setProgress(nx); x.set((rtl ? -1 : 1) * nx * max); if (nx >= 1 && !requiresHold) complete() }
          if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); complete() }
          if (e.key === (rtl ? 'ArrowRight' : 'ArrowLeft')) { e.preventDefault(); const nx = Math.max(0, progress - 0.34); setProgress(nx); x.set((rtl ? -1 : 1) * nx * max) }
        }}
      >
        {done ? <Check size={20} strokeWidth={2} /> : <ChevronsRight size={20} strokeWidth={1.75} className="flip-rtl" />}
        {holding > 0 && <svg className="pointer-events-none absolute inset-0" viewBox="0 0 48 52" aria-hidden><rect x="1" y="1" width="46" height="50" rx="3" fill="none" stroke="var(--on-accent)" strokeWidth="2" pathLength={1} strokeDasharray={1} strokeDashoffset={1 - holding} /></svg>}
      </motion.div>
    </div>
  )
}

export function ConsequenceLine({ text, className }: { text?: string | null; className?: string }) {
  if (!text) return null
  return <p className={cn('rounded-sm border-s-2 border-accent bg-accent-wash px-3 py-2 text-[13px] text-ink', className)} data-testid="consequence-line">{text.replace(/USD ([\d,]+)/g, (_, n: string) => `USD ${n}`)}</p>
}

export function RecommendationLine({ card, className }: { card: Pick<ApprovalCard, 'recommendation'>; className?: string }) {
  const r = card.recommendation
  const parts = r.checks?.filter((c) => c.ok).map((c) => c.label) ?? []
  const bad = r.checks?.filter((c) => !c.ok) ?? []
  return (
    <p className={cn('text-[13px]', className)}>
      <span className={cn('font-medium', r.verdict === 'within_policy' ? 'text-ok' : 'text-warn')}>{r.verdict === 'within_policy' ? 'Within policy' : r.verdict === 'flagged' ? 'Flagged' : 'Needs attention'}</span>
      {parts.length > 0 && <span className="text-muted"> · {parts.slice(0, 2).join(' · ')}</span>}
      {bad.length > 0 && <span className="text-warn"> · {bad.map((b) => b.label).join(' · ')}</span>}
    </p>
  )
}

/** Press and hold for 0.9 s. Releasing early cancels. Keyboard users hold Space or Enter. */
export function HoldButton({ onConfirm, children, className }: { onConfirm: () => void; children: React.ReactNode; className?: string }) {
  const [p, setP] = useState(0)
  const raf = useRef<number | null>(null)
  const start = () => {
    const t0 = performance.now()
    const tick = (now: number) => {
      const v = Math.min(1, (now - t0) / 900)
      setP(v)
      if (v >= 1) { raf.current = null; setP(0); navigator.vibrate?.(18); onConfirm(); return }
      raf.current = requestAnimationFrame(tick)
    }
    raf.current = requestAnimationFrame(tick)
  }
  const stop = () => { if (raf.current) cancelAnimationFrame(raf.current); raf.current = null; setP(0) }
  useEffect(() => () => stop(), [])
  return (
    <button type="button" className={cn('relative inline-flex h-11 min-w-44 select-none items-center justify-center gap-2 overflow-hidden rounded-sm bg-accent px-5 text-[15px] font-medium text-on-accent', className)}
      onPointerDown={start} onPointerUp={stop} onPointerLeave={stop} onPointerCancel={stop}
      onKeyDown={(e) => { if ((e.key === ' ' || e.key === 'Enter') && !e.repeat) start() }} onKeyUp={(e) => { if (e.key === ' ' || e.key === 'Enter') stop() }} onBlur={stop}
      aria-label="Press and hold to approve" data-testid="hold-button">
      <span className="absolute inset-y-0 start-0 bg-on-accent/25" style={{ width: `${p * 100}%` }} aria-hidden />
      <span className="relative inline-flex items-center gap-2">{children}</span>
    </button>
  )
}

/** Approve flow: below the threshold approve at once (5 s undo), above it ask for press-and-hold first. */
export function useApproveFlow() {
  const approve = useApprove()
  const [pending, setPending] = useState<ApprovalCard | null>(null)
  const start = useCallback((card: ApprovalCard) => { if (card.requires_hold) setPending(card); else approve(card) }, [approve])
  const dialog = (
    <Dialog open={!!pending} onOpenChange={(o) => !o && setPending(null)} title="Hold to approve" description={pending ? `${pending.request.number} is above the confirmation threshold. Press and hold to approve USD ${formatUsd(pending.request.total_usd_minor)}.` : undefined}
      footer={<Button variant="secondary" onClick={() => setPending(null)}>Cancel</Button>}>
      <div className="flex flex-col items-start gap-3">
        <ConsequenceLine text={pending?.consequence} className="w-full" />
        <HoldButton onConfirm={() => { if (pending) approve(pending, { hold: true }); setPending(null) }}><Check size={16} strokeWidth={2} />Hold to approve</HoldButton>
      </div>
    </Dialog>
  )
  return { start, dialog }
}

export const usdText = (cents: number) => `USD ${formatUsd(cents)}`
export { Undo2 }
