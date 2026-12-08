import { Link } from '@tanstack/react-router'
import { motion } from 'motion/react'
import { RailPill } from '@/components/rail'
import { Amount, Avatar, StatusBadge } from '@/components/ui/data'
import { Badge } from '@/components/ui/data'
import { ago } from '@/lib/time'
import type { RequestSummary } from '@/api/types'
import { cn } from '@/lib/cn'
import { Briefcase, Plane } from 'lucide-react'

export function ProjectChip({ project }: { project: RequestSummary['project'] }) {
  if (!project) return null
  return (
    <Badge tone="neutral" icon={project.kind === 'trip' ? <Plane size={11} strokeWidth={1.5} /> : <Briefcase size={11} strokeWidth={1.5} />}>{project.name}</Badge>
  )
}

/** One request as a row: shared-element title and amount carry into the detail page. */
export function RequestRow({ r, className, showStatus = true }: { r: RequestSummary; className?: string; showStatus?: boolean }) {
  return (
    <Link to="/requests/$id" params={{ id: r.id }} className={cn('group flex items-center gap-4 border-b border-line bg-surface px-5 py-3.5 transition-colors hover:bg-accent-wash focus-visible:bg-accent-wash md:px-8', className)} style={{ textDecoration: 'none', color: 'inherit' }}>
      <Avatar name={r.requester.display_name} />
      <div className="min-w-0 flex-1">
        <motion.p layoutId={`title-${r.id}`} layout="position" className="truncate text-[14px] font-medium text-ink">{r.title}</motion.p>
        <p className="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-[12.5px] text-muted">
          <span className="num">{r.number}</span><span>{r.requester.display_name}</span><span className="max-md:hidden">·</span>
          <span className="max-md:hidden">{ago(r.submitted_at ?? r.created_at, Date.now())}</span>
          <span className="md:hidden"><RailPill rail={r.rail} status={r.status} /></span>
        </p>
      </div>
      <div className="hidden items-center gap-3 md:flex"><ProjectChip project={r.project} /><RailPill rail={r.rail} status={r.status} /></div>
      <div className="flex flex-col items-end gap-1">
        <motion.div layoutId={`amt-${r.id}`} layout="position"><Amount money={r.amount} usd={r.total_usd_minor} showUsd size="md" /></motion.div>
        {showStatus && <StatusBadge status={r.status} />}
      </div>
    </Link>
  )
}
