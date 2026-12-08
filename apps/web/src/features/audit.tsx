import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { Download, ShieldCheck, ShieldX } from 'lucide-react'
import { useState } from 'react'
import { api } from '@/api'
import { problemText, useAction, useMe } from '@/api/hooks'
import { toast } from '@/components/ui/toast'
import type { AuditEntry, ChainVerification } from '@/api/types'
import { Button } from '@/components/ui/button'
import { DataTable, EmptyState, PageHeader, RowsSkeleton, type Column } from '@/components/ui/data'
import { Input } from '@/components/ui/form'
import { formatDateTime } from '@/lib/time'
import { cn } from '@/lib/cn'

function detail(e: AuditEntry): string {
  const d = (e.data ?? {}) as Record<string, unknown>
  const bits: string[] = []
  if (d.number) bits.push(String(d.number))
  if (d.step_kind) bits.push(String(d.step_kind).replace('_', ' '))
  if (d.result) bits.push(String(d.result))
  if (d.reason) bits.push(`"${String(d.reason)}"`)
  if (d.note) bits.push(`"${String(d.note)}"`)
  if (d.invoice_ref) bits.push(`invoice ${String(d.invoice_ref)}`)
  if (typeof d.delta_bps === 'number') bits.push(`${d.delta_bps >= 0 ? '+' : ''}${(d.delta_bps / 100).toFixed(1)}%`)
  if (d.to_rev) bits.push(`revision ${String(d.to_rev)}`)
  if (d.version) bits.push(`version ${String(d.version)}`)
  if (d.title) bits.push(String(d.title))
  return bits.join(' · ')
}

export default function Audit() {
  const [q, setQ] = useState('')
  const [action, setAction] = useState('')
  const { data, isLoading } = useQuery({ queryKey: ['audit', 'search', action], queryFn: () => api.audit({ action: action || undefined, limit: 200 }) })
  const [result, setResult] = useState<ChainVerification | null>(null)
  const { data: me } = useMe()
  const tamper = useAction<void, { tampered_seq?: number }>(async (_, key) => api.tamperAudit({ key }), { onSuccess: (r) => { toast({ kind: 'error', title: `Demo: audit row ${r.tampered_seq ?? ''} was altered behind the application`, body: 'Run verify to see it caught.', duration: 8000 }); setResult(null) }, onError: (e) => toast({ kind: 'error', title: 'Demo tool unavailable', body: problemText(e) }), invalidate: false })
  const untamper = useAction<void, { restored?: boolean }>(async (_, key) => api.untamperAudit({ key }), { onSuccess: () => { toast({ kind: 'ok', title: 'Demo: audit row restored' }); setResult(null) }, onError: (e) => toast({ kind: 'error', title: 'Demo tool unavailable', body: problemText(e) }), invalidate: false })
  const verify = useAction<void, ChainVerification>(async () => api.verifyAudit(), { onSuccess: (r) => setResult(r), invalidate: false })
  const rows = (data?.items ?? []).filter((e) => !q || JSON.stringify(e).toLowerCase().includes(q.toLowerCase()))
  const cols: Column<AuditEntry>[] = [
    { key: 'seq', header: '#', hideOnMobile: true, sort: (a, b) => a.seq - b.seq, cell: (e) => <span className="num text-muted">{e.seq}</span> },
    { key: 'ts', header: 'When (Dubai)', sort: (a, b) => a.ts.localeCompare(b.ts), cell: (e) => <time dateTime={e.ts} title={`UTC ${e.ts}`} className="num whitespace-nowrap">{formatDateTime(e.ts)}</time> },
    { key: 'actor', header: 'Who', cell: (e) => <span>{e.actor?.display_name ?? 'System'}{e.on_behalf_of ? <span className="text-accent"> on behalf of {e.on_behalf_of.display_name}</span> : null}</span> },
    { key: 'action', header: 'Action', sort: (a, b) => a.action.localeCompare(b.action), cell: (e) => <span className="num text-[13px]">{e.action}</span> },
    { key: 'role', header: 'Role', hideOnMobile: true, cell: (e) => <span className="text-muted">{e.actor_role ?? ''}</span> },
    { key: 'subject', header: 'Detail', hideOnMobile: true, cell: (e) => <span className="text-[13px] text-ink-2">{e.request_id ? <Link to="/requests/$id" params={{ id: e.request_id }} className="me-2">Open</Link> : null}{detail(e)}</span> },
    { key: 'hash', header: 'Hash', hideOnMobile: true, cell: (e) => <span className="num text-[12px] text-muted" title={e.hash}>{e.hash.slice(0, 10)}</span> },
  ]
  return (
    <div>
      <PageHeader eyebrow="Append-only record" title="Audit" sub="Every action, who did it and when. Each row is chained to the one before it, so a change anywhere is detectable." actions={<>
        <Button variant="secondary" loading={verify.isPending} onClick={() => verify.run()} data-testid="audit-verify"><ShieldCheck size={16} strokeWidth={1.5} />Verify hash chain</Button>
        <Button asChild variant="secondary"><a href={api.auditCsvUrl()} download="preflight-audit.csv" data-testid="audit-export" style={{ textDecoration: 'none' }}><Download size={16} strokeWidth={1.5} />Export CSV</a></Button>
      </>} />
      {result && (
        <div role="status" className={cn('flex items-center gap-3 border-b border-line px-5 py-3 text-[14px] md:px-8', result.ok ? 'bg-ok-wash text-ok' : 'bg-bad-wash text-bad')} data-testid="chain-status" data-ok={result.ok}>
          {result.ok ? <ShieldCheck size={18} /> : <ShieldX size={18} />}
          {result.ok ? <span>Chain intact. <span className="num">{result.checked}</span> entries checked, head <span className="num">{result.head_hash.slice(0, 12)}</span>.</span> : <span>Chain broken at entry <span className="num">{result.first_bad_seq}</span>. Entries after it cannot be trusted.</span>}
        </div>
      )}
      {me?.roles.includes('admin') && (
        <div className="flex flex-wrap items-center gap-3 border-b border-line bg-warn-wash px-5 py-2.5 text-[13px] text-warn md:px-8" data-testid="tamper-tools">
          <span>Demo tools: show that tampering is caught.</span>
          <Button size="sm" variant="secondary" loading={tamper.isPending} onClick={() => tamper.run()} data-testid="audit-tamper">Alter one audit row</Button>
          <Button size="sm" variant="ghost" loading={untamper.isPending} onClick={() => untamper.run()} data-testid="audit-untamper">Restore it</Button>
        </div>
      )}
      <div className="flex flex-wrap gap-3 border-b border-line px-5 py-3 md:px-8">
        <Input aria-label="Search the audit log" placeholder="Search who, what, request number" value={q} onChange={(e) => setQ(e.target.value)} className="max-w-xs" />
        <Input aria-label="Filter by action" placeholder="Action, for example step.approved" value={action} onChange={(e) => setAction(e.target.value)} className="num max-w-xs" />
      </div>
      {isLoading ? <RowsSkeleton rows={8} /> : <DataTable caption="Audit log" rows={rows} rowKey={(e) => String(e.seq)} rowTestId="audit-row" columns={cols} initialSort={{ key: 'seq', dir: 'desc' }} empty={<EmptyState title="No entries" body="Nothing matches that search." />} />}
    </div>
  )
}
