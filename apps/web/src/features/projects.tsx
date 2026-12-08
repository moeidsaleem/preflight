import { Link, useNavigate } from '@tanstack/react-router'
import { Plane, Plus, Briefcase } from 'lucide-react'
import { useState } from 'react'
import { api } from '@/api'
import { problemText, useAction, useMe, useProjects } from '@/api/hooks'
import type { Project } from '@/api/types'
import { Button } from '@/components/ui/button'
import { DataTable, EmptyState, PageHeader, RowsSkeleton, type Column } from '@/components/ui/data'
import { Field, Input, Select } from '@/components/ui/form'
import { Dialog } from '@/components/ui/overlay'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { toast } from '@/components/ui/toast'
import { formatUsd, toMinor } from '@/lib/money'

export function BudgetBar({ p }: { p: Project }) {
  if (!p.budget_usd_minor) return <span className="text-muted">No budget</span>
  const pct = Math.min(100, ((p.committed_usd_minor ?? 0) / p.budget_usd_minor) * 100)
  return (
    <div className="w-40 max-w-full" role="img" aria-label={`${Math.round(pct)} percent of budget committed`}>
      <div className="h-1.5 w-full rounded-[1px] bg-line"><div className="h-full rounded-[1px] bg-accent" style={{ width: `${pct}%` }} /></div>
      <p className="num mt-1 text-[11.5px] text-muted">{Math.round(pct)}% of {formatUsd(p.budget_usd_minor, { compact: true })}</p>
    </div>
  )
}

export function projectColumns(): Column<Project>[] {
  return [
    { key: 'name', header: 'Name', sort: (a, b) => a.name.localeCompare(b.name), cell: (p) => <span className="block"><span className="inline-flex items-center gap-2 font-medium">{p.kind === 'trip' ? <Plane size={14} strokeWidth={1.5} className="shrink-0 text-muted" /> : <Briefcase size={14} strokeWidth={1.5} className="shrink-0 text-muted" />}{p.name}</span><span className="num mt-0.5 block text-[12px] font-normal text-muted">{p.code}</span><span className="mt-2 block md:hidden"><BudgetBar p={p} /></span></span> },
    { key: 'travellers', header: 'Travellers', align: 'end', hideOnMobile: true, cell: (p) => (p.kind === 'trip' ? <span className="num">{(p as Project & { travellers?: number }).travellers ?? 0}</span> : <span className="text-muted">n/a</span>) },
    { key: 'committed', header: 'Committed (USD)', align: 'end', sort: (a, b) => (a.committed_usd_minor ?? 0) - (b.committed_usd_minor ?? 0), cell: (p) => <span className="num">{formatUsd(p.committed_usd_minor ?? 0)}</span> },
    { key: 'approved', header: 'Approved (USD)', align: 'end', hideOnMobile: true, sort: (a, b) => (a.approved_usd_minor ?? 0) - (b.approved_usd_minor ?? 0), cell: (p) => <span className="num">{formatUsd(p.approved_usd_minor ?? 0)}</span> },
    { key: 'paid', header: 'Paid (USD)', align: 'end', hideOnMobile: true, cell: (p) => <span className="num">{formatUsd(p.paid_usd_minor ?? 0)}</span> },
    { key: 'budget', header: 'Budget', hideOnMobile: true, cell: (p) => <BudgetBar p={p} /> },
  ]
}

export default function Projects() {
  const nav = useNavigate()
  const { data, isLoading } = useProjects()
  const { data: me } = useMe()
  const [open, setOpen] = useState(false)
  const canCreate = me?.roles.some((r) => r === 'admin' || r === 'finance' || r === 'coo' || r === 'dept_head' || r === 'manager')
  return (
    <div>
      <PageHeader eyebrow="Spend by tag" title="Projects and trips" sub="Every request is tagged. These totals answer what a project or trip has cost us in total." actions={canCreate ? <Button onClick={() => setOpen(true)}><Plus size={16} />Add</Button> : undefined} />
      <Tabs defaultValue="all" className="px-5 md:px-8">
        <TabsList label="Kind"><TabsTrigger value="all" count={data?.length}>All</TabsTrigger><TabsTrigger value="project" count={data?.filter((p) => p.kind === 'project').length}>Projects</TabsTrigger><TabsTrigger value="trip" count={data?.filter((p) => p.kind === 'trip').length}>Trips</TabsTrigger></TabsList>
        {(['all', 'project', 'trip'] as const).map((k) => (
          <TabsContent key={k} value={k} className="-mx-5 md:-mx-8">
            {isLoading ? <RowsSkeleton /> : <DataTable caption="Projects and trips" rows={(data ?? []).filter((p) => k === 'all' || p.kind === k)} rowKey={(p) => p.id} onRowClick={(p) => void nav({ to: '/projects/$id', params: { id: p.id } })} columns={projectColumns()} empty={<EmptyState title="Nothing here yet" />} />}
          </TabsContent>
        ))}
      </Tabs>
      <AddProject open={open} onOpenChange={setOpen} />
    </div>
  )
}

export function AddProject({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
  const [kind, setKind] = useState<'project' | 'trip'>('project')
  const [name, setName] = useState('')
  const [code, setCode] = useState('')
  const [budget, setBudget] = useState('')
  const act = useAction(async (_: void, key) => api.createProject({ kind, code: code.trim().toUpperCase(), name: name.trim(), budget_usd_minor: budget ? toMinor(Number(budget), 'USD') : undefined }, { key }), {
    onSuccess: () => { toast({ kind: 'ok', title: `${kind === 'trip' ? 'Trip' : 'Project'} added` }); onOpenChange(false); setName(''); setCode(''); setBudget('') },
    onError: (e) => toast({ kind: 'error', title: 'Could not add', body: problemText(e) }),
  })
  return (
    <Dialog open={open} onOpenChange={onOpenChange} title="Add a project or trip" footer={<><Button variant="secondary" onClick={() => onOpenChange(false)}>Cancel</Button><Button disabled={!name.trim() || !code.trim()} loading={act.isPending} onClick={() => act.run()}>Add</Button></>}>
      <div className="space-y-4">
        <Field label="Kind" htmlFor="pk"><Select id="pk" value={kind} onValueChange={(v) => setKind(v as 'project' | 'trip')} options={[{ value: 'project', label: 'Project' }, { value: 'trip', label: 'Trip' }]} /></Field>
        <Field label="Name" htmlFor="pn"><Input id="pn" value={name} onChange={(e) => setName(e.target.value)} /></Field>
        <div className="grid grid-cols-2 gap-3"><Field label="Code" htmlFor="pc"><Input id="pc" value={code} onChange={(e) => setCode(e.target.value)} className="num uppercase" /></Field><Field label="Budget (USD)" htmlFor="pb"><Input id="pb" inputMode="decimal" value={budget} onChange={(e) => setBudget(e.target.value)} className="num" /></Field></div>
      </div>
    </Dialog>
  )
}
export { Link }
