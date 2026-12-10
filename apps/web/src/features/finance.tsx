import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { FileUp, Sparkles } from 'lucide-react'
import { useRef, useState } from 'react'
import { AI_CAP_TITLE, aiCapOf, api } from '@/api'
import { problemText, useAction } from '@/api/hooks'
import type { InvoiceUpload, RequestSummary } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Amount, DataTable, EmptyState, PageHeader, RowsSkeleton, Stat, StatusBadge, type Column } from '@/components/ui/data'
import { Sheet } from '@/components/ui/overlay'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { toast } from '@/components/ui/toast'
import { cn } from '@/lib/cn'
import { formatUsd } from '@/lib/money'
import { RailPill } from '@/components/rail'
import { FxRates } from './fx-rates'

export default function Finance() {
  const nav = useNavigate()
  const [stage, setStage] = useState<'approved' | 'invoiced' | 'paid' | 'unpaid'>('unpaid')
  const { data, isLoading } = useQuery({ queryKey: ['finance', stage], queryFn: () => api.financeQueue(stage) })
  const [match, setMatch] = useState<InvoiceUpload | null>(null)
  const file = useRef<HTMLInputElement>(null)
  const upload = useAction(async (f: File, key) => api.uploadInvoice(f, { key }), { onSuccess: (r) => setMatch(r), onError: (e) => toast({ kind: 'error', title: aiCapOf(e) ? AI_CAP_TITLE : 'Could not read the invoice', body: problemText(e), testId: aiCapOf(e) ? 'ai-cap-toast' : undefined }), invalidate: false })
  const decide = useAction(async (v: { att: string; req: string; d: 'confirm' | 'reject' }, key) => api.decideMatch(v.att, v.req, v.d, { key }), { onSuccess: (_, v) => { toast({ kind: 'ok', title: v.d === 'confirm' ? 'Invoice matched' : 'Match rejected' }); setMatch(null) }, onError: (e) => toast({ kind: 'error', title: 'Could not record', body: problemText(e) }) })
  const t = data?.totals_usd_minor
  const cols: Column<RequestSummary>[] = [
    { key: 'number', header: 'No.', hideOnMobile: true, sort: (a, b) => a.number.localeCompare(b.number), cell: (r) => <span className="num text-[13px]">{r.number}</span> },
    { key: 'title', header: 'Request', sort: (a, b) => a.title.localeCompare(b.title), cell: (r) => <span className="font-medium">{r.title}<span className="block text-[12px] font-normal text-muted"><span className="num md:hidden">{r.number} · </span>{r.requester.display_name}</span><span className="mt-1.5 block md:hidden"><StatusBadge status={r.status} /></span></span> },
    { key: 'status', header: 'Stage', hideOnMobile: true, cell: (r) => <StatusBadge status={r.status} /> },
    { key: 'rail', header: 'Approvals', hideOnMobile: true, cell: (r) => <RailPill rail={r.rail} status={r.status} /> },
    { key: 'amount', header: 'Amount', align: 'end', sort: (a, b) => a.total_usd_minor - b.total_usd_minor, cell: (r) => <Amount money={r.amount} usd={r.total_usd_minor} showUsd /> },
  ]
  return (
    <div>
      <PageHeader eyebrow="Payments" title="Finance" sub="Everything approved, what is invoiced, what is paid and what is still owed." actions={<>
        <input ref={file} data-testid="invoice-upload" type="file" accept="application/pdf,image/*" className="sr-only" aria-label="Invoice file" onChange={(e) => { const f = e.target.files?.[0]; if (f) upload.run(f); e.currentTarget.value = '' }} />
        <Button loading={upload.isPending} onClick={() => file.current?.click()}><FileUp size={16} strokeWidth={1.5} />Upload invoice</Button>
      </>} />
      <div className="grid grid-cols-2 divide-x divide-line border-b border-line rtl:divide-x-reverse md:grid-cols-4" data-testid="finance-pipeline">
        <Stat label="Approved, unpaid" value={<span>USD {formatUsd(t?.approved ?? 0, { compact: true })}</span>} sub={`${data?.counts?.approved ?? 0} requests`} />
        <Stat label="Invoiced" value={<span>USD {formatUsd(t?.invoiced ?? 0, { compact: true })}</span>} sub={`${data?.counts?.invoiced ?? 0} requests`} />
        <Stat label="Paid" value={<span>USD {formatUsd(t?.paid ?? 0, { compact: true })}</span>} sub={`${data?.counts?.paid ?? 0} requests`} className="max-md:border-t" />
        <div className="flex flex-col justify-center gap-2 px-5 py-4 max-md:border-t" role="img" aria-label="Ageing of unpaid requests">
          <span className="eyebrow">Unpaid ageing</span>
          <div className="flex items-end gap-1.5">{(data?.ageing ?? []).map((a) => <div key={a.bucket} className="flex flex-1 flex-col items-center gap-1"><div className="w-full rounded-[1px] bg-accent" style={{ height: Math.max(4, Math.min(44, a.usd_minor / 150000)) }} /><span className="num text-[10.5px] text-muted">{a.bucket}</span></div>)}</div>
        </div>
      </div>
      <Tabs value={stage} onValueChange={(v) => setStage(v as typeof stage)} className="px-5 md:px-8">
        <TabsList label="Stage"><TabsTrigger value="unpaid">Unpaid</TabsTrigger><TabsTrigger value="approved">Approved</TabsTrigger><TabsTrigger value="invoiced">Invoiced</TabsTrigger><TabsTrigger value="paid">Paid</TabsTrigger></TabsList>
        <TabsContent value={stage} className="-mx-5 md:-mx-8">
          {isLoading ? <RowsSkeleton /> : <DataTable caption="Finance queue" rows={data?.rows ?? []} rowKey={(r) => r.id} rowTestId="finance-row" columns={cols} onRowClick={(r) => void nav({ to: '/requests/$id', params: { id: r.id } })} empty={<EmptyState title="Nothing here" body="No requests at this stage." />} />}
        </TabsContent>
      </Tabs>
      <section className="border-t border-line px-5 py-6 md:px-8" aria-label="Month-end rates"><h2 className="mb-3 text-[16px]">Month-end rates</h2><FxRates /></section>
      <Sheet open={!!match} onOpenChange={(o) => !o && setMatch(null)} title="Invoice match" description="The invoice was read and compared with approved requests. You confirm or reject.">
        {match && (
          <div className="space-y-5">
            <div className="rounded-sm border border-line bg-surface-2 p-3 text-[13px]"><p className="flex items-center gap-2 font-medium"><Sparkles size={14} />{match.attachment.filename}</p>
              <p className="mt-1 text-muted">{match.attachment.extraction?.fields.supplier?.value} · {match.attachment.extraction?.fields.invoice_number?.value} {match.attachment.extraction?.fields.amount?.value ? `· ${match.attachment.extraction.fields.amount.value.currency} ${match.attachment.extraction.fields.amount.value.amount_minor / 100}` : ''}</p></div>
            {match.matches.length === 0 && <p className="text-[14px] text-muted">No approved request looks like this invoice.</p>}
            <ul className="space-y-3">{match.matches.map((m) => (
              <li key={m.request_id} className="rounded-md border border-line-strong bg-surface p-3.5">
                <div className="flex items-center justify-between gap-3"><p className="text-[14px] font-medium">{m.title}</p><span className={cn('num rounded-[3px] px-1.5 text-[12px]', m.score >= 0.9 ? 'bg-ok-wash text-ok' : m.score >= 0.75 ? 'bg-warn-wash text-warn' : 'bg-surface-2 text-muted')}>{Math.round(m.score * 100)}%</span></div>
                <p className="num text-[12px] text-muted">{m.request_number}</p>
                <ul className="mt-1.5 text-[12.5px] text-ink-2">{m.reasons?.map((r) => <li key={r}>{r}</li>)}</ul>
                <div className="mt-3 flex gap-2"><Button size="sm" data-testid="match-confirm" onClick={() => decide.run({ att: m.attachment_id, req: m.request_id, d: 'confirm' })}>Confirm match</Button><Button size="sm" variant="ghost" onClick={() => decide.run({ att: m.attachment_id, req: m.request_id, d: 'reject' })}>Not a match</Button></div>
              </li>))}</ul>
          </div>
        )}
      </Sheet>
    </div>
  )
}
