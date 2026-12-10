import { useMachine } from '@xstate/react'
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { ArrowLeft, ArrowRight, Check, FileUp, Sparkles, X } from 'lucide-react'
import { AnimatePresence, motion, useReducedMotion } from 'motion/react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { AI_CAP_TITLE, aiCapOf, api, ApiError } from '@/api'
import { problemText, useAction, useCategories, useFx, useMe, useProjects } from '@/api/hooks'
import type { RequestInput, RoutePreview } from '@/api/types'
import { AiCapNotice } from '@/components/ai-cap-notice'
import { Button } from '@/components/ui/button'
import { Amount, Badge, NumBadge, PageHeader } from '@/components/ui/data'
import { Combobox, Field, Input, Select, Textarea, Toggle } from '@/components/ui/form'
import { toast } from '@/components/ui/toast'
import { cn } from '@/lib/cn'
import { CURRENCIES, FALLBACK_RATES, formatNumber, formatUsd, toMinor, toUsdMinor } from '@/lib/money'
import { newKey } from '@/lib/idempotency'
import { formatMonth } from '@/lib/time'
import { stepLabel } from '@/components/rail'
import { createWizardMachine, guards, STEPS, type StepId, type WizardCtx } from './wizard-machine'
import { Avatar } from '@/components/ui/data'
import { useI18n } from '@/lib/i18n'


export default function Wizard() {
  const nav = useNavigate()
  const reduce = useReducedMotion()
  const { t } = useI18n()
  const { data: me } = useMe()
  const cats = useCategories()
  const fx = useFx()
  const machine = useMemo(() => createWizardMachine({ extract: (f) => api.extract(f).catch((e) => { if (aiCapOf(e)) throw e; return null }) }), [])
  const [snap, send] = useMachine(machine)
  const c = snap.context
  const step = (typeof snap.value === 'string' ? snap.value : Object.keys(snap.value)[0]) as StepId
  const idx = STEPS.indexOf(step)
  const set = (field: keyof WizardCtx, value: unknown) => send({ type: 'SET', field, value })
  useEffect(() => { if (me && c.currency === 'USD' && !c.amount) { const cur = me.user.site_name ? undefined : undefined; void cur } }, [me, c.currency, c.amount])
  const dirKey = useRef(idx)
  const forward = idx >= dirKey.current
  useEffect(() => { dirKey.current = idx }, [idx])

  const tagKind = c.category?.requires_tag
  const projects = useProjects(tagKind ?? undefined)
  const rateMonth = fx.data?.find((x) => x.currency === c.currency)?.month
  const rate = useMemo(() => {
    const r = fx.data?.find((x) => x.currency === c.currency)
    return r ? Number(r.usd_per_unit) : (FALLBACK_RATES[c.currency] ?? 1)
  }, [fx.data, c.currency])
  const minor = toMinor(Number(c.amount.replace(/,/g, '')) || 0, c.currency)
  // A subscription is approved once a year, on the annual total.
  const term = c.recurring ? 12 : Math.max(1, Number(c.termMonths) || 1)
  const usd = toUsdMinor({ amount_minor: minor, currency: c.currency }, rate)
  const total = c.perMonth ? usd * term : usd
  const threshold = (tagKind === 'trip' ? me?.policy.travel_threshold_usd_minor : me?.policy.coo_threshold_usd_minor) ?? 500000

  const canNext = step === 'category' ? guards.hasCategory(c) : step === 'target' ? guards.hasTarget(c) : step === 'amount' ? guards.hasAmount(c) : step === 'quote' ? guards.hasQuoteOrReason(c) : true

  const draftKey = useRef(newKey())
  const [route, setRoute] = useState<RoutePreview | null>(null)
  const [routeErr, setRouteErr] = useState<string | null>(null)
  const input = (): RequestInput => ({
    title: c.title.trim(), description: c.description.trim(), vendor: c.vendor.trim() || undefined, category_id: c.category!.id!, project_id: c.projectId,
    amount: { amount_minor: minor, currency: c.currency }, amount_is_per_month: c.perMonth, term_months: term, recurring: c.recurring, renewal_date: c.recurring && c.renewalDate ? c.renewalDate : null,
    after_the_fact: c.afterTheFact, no_quote_reason: c.quote ? null : c.noQuoteReason.trim(),
  })
  const draft = useRef<{ id: string; version: number } | null>(null)
  const quoteId = useRef<string | null>(null)
  const loadRoute = async () => {
    setRoute(null); setRouteErr(null)
    try {
      if (!draft.current) {
        const r = await api.createRequest(input(), { key: draftKey.current })
        draft.current = { id: r.id, version: r.version }
      }
      let attachmentId = quoteId.current
      if (c.quote?.file && !attachmentId) {
        attachmentId = (await api.uploadAttachment(draft.current.id, c.quote.file, 'quote')).id
        quoteId.current = attachmentId
      }
      const r = await api.updateDraft(draft.current.id, { ...input(), quote_attachment_id: attachmentId }, { version: draft.current.version })
      draft.current = { id: r.id, version: r.version }
      setRoute(await api.previewRoute(draft.current.id))
    } catch (e) { setRouteErr(problemText(e)) }
  }
  useEffect(() => { if (step === 'review') void loadRoute() }, [step]) // eslint-disable-line react-hooks/exhaustive-deps

  const submit = useAction(async (_: void, key) => {
    if (!draft.current) throw new Error('No draft')
    return api.submit(draft.current.id, { key, version: draft.current.version })
  }, {
    onSuccess: (r) => { toast({ kind: 'ok', title: `${r.number} submitted`, body: 'Your approvers have been notified.' }); void nav({ to: '/requests/$id', params: { id: r.id } }) },
    onError: (e) => toast({ kind: 'error', title: e instanceof ApiError && e.type === 'self_approval' ? 'Blocked: no self-approval' : 'Could not submit', body: problemText(e) }),
  })

  return (
    <div data-testid="wizard">
      <PageHeader eyebrow="New request" title="Ask before you spend" sub="Short form, routed by policy. You will see exactly who has to approve before you submit." />
      <ol className="flex border-b border-line px-5 md:px-8" aria-label="Steps">
        {STEPS.map((s, i) => (
          <li key={s} className="flex flex-1 items-center gap-2 border-b-2 py-3 text-[13px] md:flex-none md:pe-8" style={{ borderColor: i === idx ? 'var(--accent)' : 'transparent' }} aria-current={i === idx ? 'step' : undefined}>
            <NumBadge n={i < idx ? '✓' : i + 1} active={i === idx} className={i < idx ? 'bg-accent-wash' : ''} />
            <span className={cn('max-md:hidden', i === idx ? 'text-ink' : 'text-muted')}>{t(`ui.step.${s}`)}</span>
          </li>
        ))}
      </ol>
      <p className="border-b border-line px-5 py-2 text-[13px] text-muted md:hidden" aria-hidden>{idx + 1} of {STEPS.length}, {t(`ui.step.${step}`)}</p>
      <div className="grid lg:grid-cols-[1fr_22rem] lg:divide-x lg:divide-line rtl:lg:divide-x-reverse">
        <div className="min-h-[24rem] px-5 py-8 md:px-8">
          <AnimatePresence mode="wait" initial={false}>
            <motion.div key={step} initial={reduce ? { opacity: 0 } : { opacity: 0, x: forward ? 24 : -24 }} animate={{ opacity: 1, x: 0 }} exit={{ opacity: 0 }} transition={{ type: 'spring', stiffness: 400, damping: 36 }} className="max-w-xl">
              {step === 'category' && (
                <fieldset>
                  <legend className="mb-4 text-[18px] font-medium text-heading">What are you buying?</legend>
                  <div className="grid gap-2 sm:grid-cols-2" role="radiogroup" aria-label="Category">
                    {(cats.data ?? []).filter((x) => x.active !== false).map((x) => (
                      <button key={x.code} data-testid="wizard-category" data-code={x.code} role="radio" aria-checked={c.category?.code === x.code} onClick={() => send({ type: 'CATEGORY', category: x })} className={cn('flex min-h-14 items-center justify-between rounded-sm border px-4 text-start text-[14px] transition-colors', c.category?.code === x.code ? 'border-accent bg-accent-wash' : 'border-line-strong bg-surface hover:bg-surface-2')}>
                        <span>{x.name}</span>
                        {x.is_it && <Badge tone="neutral">IT review</Badge>}
                      </button>
                    ))}
                  </div>
                </fieldset>
              )}
              {step === 'target' && (
                <div className="space-y-4">
                  <h2 className="text-[18px]">{tagKind === 'trip' ? 'Which trip is this for?' : tagKind === 'project' ? 'Which project is this for?' : 'Tag a project or trip (optional)'}</h2>
                  <Field label={tagKind === 'trip' ? 'Trip' : 'Project or trip'} htmlFor="target" hint={tagKind ? 'Required for this category. Totals roll up per project or trip.' : 'Optional. Totals roll up per project or trip.'}>
                    <Combobox id="target" value={c.projectId ?? ''} onValueChange={(v) => set('projectId', v || null)} placeholder="Choose" searchPlaceholder="Search projects and trips" options={(projects.data ?? []).map((p) => ({ value: p.id, label: p.name, hint: p.kind === 'trip' ? 'Trip' : 'Project' }))} />
                  </Field>
                  {!tagKind && c.projectId && <Button variant="ghost" size="sm" onClick={() => set('projectId', null)}>Clear</Button>}
                </div>
              )}
              {step === 'amount' && (
                <div className="space-y-5">
                  <h2 className="text-[18px]">How much, and for how long?</h2>
                  <Field label="Short title" htmlFor="w-title"><Input id="w-title" data-testid="wizard-title" value={c.title} onChange={(e) => set('title', e.target.value)} placeholder="For example: Starlink backhaul, Kolwezi plant" /></Field>
                  <div className="grid grid-cols-[1fr_8.5rem] gap-3">
                    <Field label={c.perMonth ? 'Amount per month' : c.recurring ? 'Amount per year' : 'Amount'} htmlFor="w-amount"><Input id="w-amount" data-testid="wizard-amount" inputMode="decimal" value={c.amount} onChange={(e) => set('amount', e.target.value)} className="num" placeholder="0" /></Field>
                    <Field label="Currency" htmlFor="w-cur"><Select id="w-cur" testId="wizard-currency" value={c.currency} onValueChange={(v) => set('currency', v)} options={CURRENCIES.map((x) => ({ value: x, label: x }))} /></Field>
                  </div>
                  <div className="grid grid-cols-[8.5rem_1fr] items-end gap-3">
                    <Field label="Term (months)" htmlFor="w-term"><Input id="w-term" inputMode="numeric" value={c.recurring ? '12' : c.termMonths} disabled={c.recurring} onChange={(e) => set('termMonths', e.target.value)} className="num" /></Field>
                    <label className="flex h-10 items-center gap-3 text-[14px]"><Toggle checked={c.perMonth} onCheckedChange={(v) => set('perMonth', v)} label="Amount is per month" />Amount is the monthly price</label>
                  </div>
                  <Field label="Supplier" htmlFor="w-vendor"><Input id="w-vendor" value={c.vendor} onChange={(e) => set('vendor', e.target.value)} placeholder="Who will be paid" /></Field>
                  <Field label="What is it for?" htmlFor="w-desc" hint="One or two sentences. Approvers read this on their phone."><Textarea id="w-desc" value={c.description} onChange={(e) => set('description', e.target.value)} /></Field>
                  <label className="flex items-center gap-3 text-[14px]"><Toggle checked={c.recurring} onCheckedChange={(v) => set('recurring', v)} label="Recurring" />Recurring subscription or retainer</label>
                  {c.recurring && <Field label="Renewal date" htmlFor="w-renew" hint="Approved once for the year, on the annual total. A reminder raises next year's request before this date."><Input id="w-renew" type="date" value={c.renewalDate} onChange={(e) => set('renewalDate', e.target.value)} /></Field>}
                  <label className="flex items-center gap-3 text-[14px]"><Toggle checked={c.afterTheFact} onCheckedChange={(v) => set('afterTheFact', v)} label="Spend already happened" />The spend has already happened (emergency)</label>
                </div>
              )}
              {step === 'quote' && <QuoteStep c={c} send={send} set={set} />}
              {step === 'review' && (
                <div className="space-y-5">
                  <h2 className="text-[18px]">Review and submit</h2>
                  <dl className="divide-y divide-line border-y border-line text-[14px]">
                    {([['Category', c.category?.name, 'category'], ['Project or trip', projects.data?.find((p) => p.id === c.projectId)?.name ?? 'None', 'category'], ['Title', c.title, 'amount'], ['Supplier', c.vendor || 'Not given', 'amount'], ['Amount', `${c.currency} ${formatNumber(minor, c.currency)}${c.perMonth ? ' per month' : ''}, ${term} month${term === 1 ? '' : 's'}`, 'amount'], ['Quote', c.quote ? c.quote.name : `No quote: ${c.noQuoteReason}`, 'quote']] as const).map(([k, v, to]) => (
                      <div key={k} className="grid grid-cols-[8.5rem_1fr_auto] items-center gap-3 py-2.5"><dt className="text-muted">{k}</dt><dd className="min-w-0 break-words">{v}</dd><button className="text-[13px] text-accent underline-offset-4 hover:underline" onClick={() => send({ type: 'GO', to })}>Edit</button></div>
                    ))}
                  </dl>
                  <RoutePanel route={route} err={routeErr} />
                </div>
              )}
            </motion.div>
          </AnimatePresence>
          {c.error && <p role="alert" className="mt-4 text-[13px] text-bad">{c.error}</p>}
          <div className="mt-8 flex max-w-xl items-center justify-between gap-3 border-t border-line pt-5">
            <Button variant="ghost" onClick={() => (idx === 0 ? void nav({ to: '/' }) : send({ type: 'BACK' }))}><ArrowLeft size={15} className="flip-rtl" />{idx === 0 ? t('ui.cancel') : t('ui.back')}</Button>
            {step === 'review' ? (
              <Button size="lg" data-testid="wizard-submit" loading={submit.isPending} disabled={!route || (route.blockers?.length ?? 0) > 0} onClick={() => submit.run()}><Check size={16} strokeWidth={2} />{t('ui.submit')}</Button>
            ) : (
              <Button size="lg" data-testid="wizard-next" disabled={!canNext || c.extracting} onClick={() => send({ type: 'NEXT' })}>{t('ui.continue')}<ArrowRight size={15} className="flip-rtl" /></Button>
            )}
          </div>
        </div>
        <aside className="bg-surface px-5 py-8 lg:px-6" aria-label="Summary">
          <span className="eyebrow">{t('ui.summary')}</span>
          <div className="mt-4 space-y-4">
            <div>
              <p className="text-[12px] text-muted">{c.perMonth ? 'Monthly price' : 'Amount'}</p>
              {minor > 0 ? <Amount money={{ amount_minor: minor, currency: c.currency }} usd={usd} showUsd size="lg" className="items-start" /> : <p className="num text-[20px] text-muted">{c.currency} 0</p>}
            </div>
            <div>
              <p className="text-[12px] text-muted">{t('ui.totalCommitment')}</p>
              <p className="num text-[28px] font-medium tracking-[-0.03em]" data-testid="usd-at-locked-rate" data-usd-minor={total}>USD {formatUsd(total)}</p>
              {c.currency !== 'USD' && <p className="num text-[12px] text-muted" data-testid="fx-month">at {rate} USD per {c.currency}{rateMonth ? `, ${formatMonth(rateMonth)} month-end rate` : ''}. It locks when you submit.</p>}
            </div>
            <p className={cn('rounded-sm border px-3 py-2 text-[13px]', total >= threshold ? 'border-accent-soft bg-accent-wash' : 'border-line bg-surface-2')}>
              {total >= threshold ? `At or above the USD ${formatUsd(threshold)} limit: the COO approves too.` : `Below the USD ${formatUsd(threshold)} COO limit. The limit applies to the total commitment, not the monthly price.`}
            </p>
            {c.category?.is_it && <p className="text-[13px] text-muted">IT item: your line manager, then the COO, at any amount.</p>}
          </div>
        </aside>
      </div>
    </div>
  )
}

function QuoteStep({ c, send, set }: { c: WizardCtx; send: ReturnType<typeof useMachine<ReturnType<typeof createWizardMachine>>>[1]; set: (f: keyof WizardCtx, v: unknown) => void }) {
  const inputRef = useRef<HTMLInputElement>(null)
  const [drag, setDrag] = useState(false)
  const conf = c.extraction?.confidence
  return (
    <div className="space-y-5">
      <h2 className="text-[18px]">Attach the quote</h2>
      <div
        onDragOver={(e) => { e.preventDefault(); setDrag(true) }} onDragLeave={() => setDrag(false)}
        onDrop={(e) => { e.preventDefault(); setDrag(false); const f = e.dataTransfer.files[0]; if (f) send({ type: 'UPLOAD', file: f }) }}
        className={cn('flex flex-col items-center gap-3 rounded-md border border-dashed px-5 py-10 text-center transition-colors', drag ? 'border-accent bg-accent-wash' : 'border-line-strong bg-surface')}
      >
        <FileUp size={26} strokeWidth={1.25} className="text-muted" />
        {c.quote ? (
          <div className="flex items-center gap-2 text-[14px]"><span className="font-medium">{c.quote.name}</span><span className="num text-muted">{Math.round(c.quote.size / 1024)} KB</span><button aria-label="Remove quote" onClick={() => send({ type: 'CLEAR_QUOTE' })} className="grid size-6 place-items-center rounded-sm hover:bg-accent-wash"><X size={14} /></button></div>
        ) : <p className="text-[14px] text-ink-2">Drop a PDF or image here, or choose a file. The quote is read for you.</p>}
        <input ref={inputRef} data-testid="wizard-quote-input" type="file" accept="application/pdf,image/*" className="sr-only" aria-label="Quote file" onChange={(e) => { const f = e.target.files?.[0]; if (f) send({ type: 'UPLOAD', file: f }) }} />
        <Button variant="secondary" onClick={() => inputRef.current?.click()}>{c.quote ? 'Replace file' : 'Choose file'}</Button>
        {c.extracting && <p className="flex items-center gap-2 text-[13px] text-accent" role="status"><Sparkles size={14} className="animate-pulse" />Reading the quote</p>}
        {c.extraction && !c.extracting && (
          <p className={cn('flex items-center gap-2 text-[13px]', c.extraction.needs_review ? 'text-warn' : 'text-ok')} role="status" data-testid="ai-prefill"><Sparkles size={14} />Read supplier and amount{conf ? `, confidence ${Math.round(conf * 100)}%` : ''}.{c.extraction.needs_review ? ' Please check them before you continue.' : ' Check the figures on the next step.'}{c.extraction.demo ? ' Demo reading.' : ''}</p>
        )}
      </div>
      {c.extractNotice && !c.extracting && <AiCapNotice title={AI_CAP_TITLE} detail={c.extractNotice} />}
      {c.extraction?.flags && c.extraction.flags.length > 0 && !c.extracting && (
        <ul className="space-y-1 rounded-sm border border-warn/40 bg-warn-wash px-3 py-2 text-[13px] text-warn" aria-label="Reading flags">{c.extraction.flags.map((f) => <li key={f.code + (f.field ?? '')}>{f.message}</li>)}</ul>
      )}
      {c.extraction && !c.extracting && (
        <ul className="grid gap-2 text-[13px] sm:grid-cols-3">
          {[['Supplier', c.extraction.fields.supplier?.value, c.extraction.fields.supplier?.confidence], ['Amount', c.extraction.fields.amount?.value ? `${c.extraction.fields.amount.value.currency} ${c.extraction.fields.amount.value.amount_minor}` : undefined, c.extraction.fields.amount?.confidence], ['Currency', c.extraction.fields.amount?.value?.currency, c.extraction.fields.amount?.confidence]].map(([k, v, cf]) => (
            <li key={k as string} className="rounded-sm border border-line bg-surface px-3 py-2"><p className="text-muted">{k as string}</p><p className="num font-medium">{(v as string) ?? 'Not found'}</p>{typeof cf === 'number' && <p className="text-[11px] text-muted">{Math.round(cf * 100)}% sure</p>}</li>
          ))}
        </ul>
      )}
      {!c.quote && (
        <Field label="No quote? Say why" htmlFor="w-noquote" hint="For example: official visa fee, no quote is issued.">
          <Input id="w-noquote" data-testid="wizard-no-quote-reason" value={c.noQuoteReason} onChange={(e) => set('noQuoteReason', e.target.value)} placeholder="Reason there is no quote" />
        </Field>
      )}
    </div>
  )
}

function RoutePanel({ route, err }: { route: RoutePreview | null; err: string | null }) {
  const { t } = useI18n()
  const { data } = useQuery({ queryKey: ['users'], queryFn: () => api.users({ active: true }), staleTime: 120_000 })
  void data
  if (err) return <p role="alert" className="rounded-sm border border-bad/40 bg-bad-wash px-3 py-2 text-[13px] text-bad">{err}</p>
  if (!route) return <div className="skeleton h-24 w-full" role="status" aria-label="Building the approval route" />
  return (
    <div className="rounded-md border border-line-strong bg-surface p-4" data-testid="route-preview">
      <h3 className="mb-3 flex items-center gap-2">{t('ui.whoApproves')} <span className="text-[12px] font-normal text-muted">policy v{route.policy_version}</span></h3>
      <ol className="space-y-2.5">
        {route.steps.map((s, i) => (
          <li key={s.id} className="flex items-start gap-3 text-[14px]"><NumBadge n={i + 1} active={s.status !== 'skipped'} /><div><p className={cn('font-medium', s.status === 'skipped' && 'text-muted line-through')}><Avatar name={s.approver.display_name} size={18} className="me-1.5" />{s.approver.display_name} <span className="font-normal text-muted">{stepLabel[s.kind]}</span></p><p className="text-[12.5px] text-muted">{s.status === 'skipped' ? s.skip_reason : s.why}</p></div></li>
        ))}
      </ol>
      {route.split_flag && <p className="mt-3 rounded-sm bg-warn-wash px-3 py-2 text-[13px] text-warn">Similar spend from you with the same supplier in the last 30 days. This may be flagged as a split purchase.</p>}
      {(route.notes?.length ?? 0) > 0 && <ul className="mt-3 space-y-1 text-[12.5px] text-muted">{route.notes!.map((n) => <li key={n}>{n}</li>)}</ul>}
      {(route.blockers?.length ?? 0) > 0 && <ul role="alert" className="mt-3 space-y-1 text-[13px] text-bad">{route.blockers!.map((n) => <li key={n}>{n}</li>)}</ul>}
    </div>
  )
}
