import { Link, useNavigate, useSearch } from '@tanstack/react-router'
import { Plus, Search } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useRequests } from '@/api/hooks'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/form'
import { EmptyState, PageHeader, RowsSkeleton } from '@/components/ui/data'
import { cn } from '@/lib/cn'
import { RequestRow } from './parts'

const STATUS_CHIPS: [string, string][] = [['', 'All'], ['in_review', 'In review'], ['approved', 'Approved'], ['invoiced,paid', 'Invoiced or paid'], ['rejected,withdrawn,cancelled', 'Closed out']]

export default function Requests() {
  const search = useSearch({ from: '/app/requests' })
  const nav = useNavigate({ from: '/requests' })
  const [q, setQ] = useState(search.q ?? '')
  useEffect(() => { const h = setTimeout(() => void nav({ search: (s) => ({ ...s, q: q || undefined }), replace: true }), 250); return () => clearTimeout(h) }, [q, nav])
  const { data, isLoading } = useRequests({ scope: search.scope, status: search.status ? search.status.split(',') : undefined, q: search.q, project: search.project, category: search.category, site: search.site, department: search.department, limit: 100 })
  const scopes: [string, string][] = [['', 'Everything I can see'], ['mine', 'Mine'], ['team', 'My team'], ['department', 'Department']]
  const filtered = Boolean(search.project || search.category || search.site || search.department)
  return (
    <div>
      <PageHeader eyebrow="Requests" title="All requests" actions={<Button asChild><Link to="/requests/new"><Plus size={16} strokeWidth={1.75} />New request</Link></Button>} />
      <div className="flex flex-wrap items-center gap-3 border-b border-line px-5 py-3 md:px-8">
        <div className="relative w-full max-w-xs">
          <Search size={14} strokeWidth={1.5} className="pointer-events-none absolute start-3 top-1/2 -translate-y-1/2 text-muted" />
          <Input aria-label="Search requests" placeholder="Search number, title, supplier" value={q} onChange={(e) => setQ(e.target.value)} className="ps-9" />
        </div>
        <div className="flex flex-wrap gap-1.5" role="group" aria-label="Status filter">
          {STATUS_CHIPS.map(([v, l]) => (
            <button key={l} aria-pressed={(search.status ?? '') === v} onClick={() => void nav({ search: (s) => ({ ...s, status: v || undefined }) })} className={cn('h-8 rounded-sm border px-2.5 text-[13px]', (search.status ?? '') === v ? 'border-accent bg-accent-wash text-accent' : 'border-line-strong bg-surface hover:bg-surface-2')}>{l}</button>
          ))}
        </div>
        <div className="flex flex-wrap gap-1.5 md:ms-auto" role="group" aria-label="Scope">
          {scopes.map(([v, l]) => (
            <button key={l} aria-pressed={(search.scope ?? '') === v} onClick={() => void nav({ search: (s) => ({ ...s, scope: (v || undefined) as 'mine' | undefined }) })} className={cn('h-8 rounded-sm px-2.5 text-[13px]', (search.scope ?? '') === v ? 'bg-ink text-bg' : 'text-ink-2 hover:bg-accent-wash')}>{l}</button>
          ))}
        </div>
        {filtered && <Button size="sm" variant="ghost" onClick={() => void nav({ search: (s) => ({ ...s, project: undefined, category: undefined, site: undefined, department: undefined }) })}>Clear chart filter</Button>}
      </div>
      {isLoading ? <RowsSkeleton rows={8} /> : (data?.items.length ?? 0) === 0 ? (
        <EmptyState title="No requests match" body="Change a filter or raise a new request." action={<Button asChild><Link to="/requests/new">New request</Link></Button>} />
      ) : (
        <div>{data!.items.map((r) => <RequestRow key={r.id} r={r} />)}<p className="px-8 py-3 text-[12px] text-muted"><span className="num">{data!.total ?? data!.items.length}</span> requests, as far as your access allows.</p></div>
      )}
    </div>
  )
}
