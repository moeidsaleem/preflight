import { useQuery } from '@tanstack/react-query'
import { Link, useParams } from '@tanstack/react-router'
import { api } from '@/api'
import { Button } from '@/components/ui/button'
import { EmptyState, PageHeader, RowsSkeleton, Stat } from '@/components/ui/data'
import { formatUsd } from '@/lib/money'
import { RequestRow } from './parts'
import { BudgetBar } from './projects'

export default function ProjectDetail() {
  const { id } = useParams({ from: '/app/projects/$id' })
  const { data: p, isLoading } = useQuery({ queryKey: ['projects', 'one', id], queryFn: () => api.project(id) })
  if (isLoading) return <div className="p-8"><RowsSkeleton /></div>
  if (!p) return <EmptyState title="Not found" />
  const committed = p.committed_usd_minor ?? 0
  return (
    <div>
      <PageHeader eyebrow={p.kind === 'trip' ? 'Trip' : 'Project'} title={p.name} sub={`What has ${p.name} cost in total? Committed spend includes everything approved or still in review.`} actions={<Button asChild variant="secondary"><Link to="/requests" search={{ project: p.id }}>Open as request list</Link></Button>} />
      <div className="grid grid-cols-2 divide-x divide-line border-b border-line rtl:divide-x-reverse md:grid-cols-4">
        <Stat label="Committed" value={<span>USD {formatUsd(committed)}</span>} sub="Approved plus in review" />
        <Stat label="Approved" value={<span>USD {formatUsd(p.approved_usd_minor ?? 0)}</span>} />
        <Stat label="Paid" value={<span>USD {formatUsd(p.paid_usd_minor ?? 0)}</span>} />
        <div className="flex flex-col justify-center gap-2 px-5 py-4"><span className="eyebrow">Budget</span><BudgetBar p={p} /></div>
      </div>
      <h2 className="px-5 py-4 text-[16px] md:px-8">Requests</h2>
      <div className="border-t border-line">{(p.requests?.length ?? 0) === 0 ? <EmptyState title="No requests yet" /> : p.requests!.map((r) => <RequestRow key={r.id} r={r} />)}</div>
    </div>
  )
}
