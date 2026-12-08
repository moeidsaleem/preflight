import { useQuery } from '@tanstack/react-query'
import { useNavigate, useSearch } from '@tanstack/react-router'
import { RefreshCw } from 'lucide-react'
import { useState } from 'react'
import { api } from '@/api'
import { problemText, useAction, useCategories, useProjects, useUsers } from '@/api/hooks'
import type { Category, PolicyConfig, Role } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Badge, DataTable, EmptyState, PageHeader, RowsSkeleton, type Column } from '@/components/ui/data'
import { Field, Input, Toggle } from '@/components/ui/form'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { toast } from '@/components/ui/toast'
import { formatDateTime } from '@/lib/time'
import { formatUsd, toMinor } from '@/lib/money'
import { projectColumns, AddProject } from './projects'

const ROLES: Role[] = ['requester', 'manager', 'dept_head', 'it_approver', 'coo', 'finance', 'admin', 'auditor']

export default function Admin() {
  const { tab = 'policy' } = useSearch({ from: '/app/admin' })
  const nav = useNavigate({ from: '/admin' })
  return (
    <div>
      <PageHeader eyebrow="Administration" title="Admin" sub="Policy is versioned: a new version applies to new requests only. Old requests keep the version they were submitted under." />
      <Tabs value={tab} onValueChange={(v) => void nav({ search: { tab: v as 'policy' } })} className="px-5 md:px-8">
        <TabsList label="Admin sections">
          {[['policy', 'Policy'], ['categories', 'Categories'], ['projects', 'Projects and trips'], ['users', 'Users and roles'], ['fx', 'FX rates'], ['scim', 'SCIM'], ['notifications', 'Notifications'], ['queue', 'Dead letters']].map(([v, l]) => <TabsTrigger key={v} value={v!}>{l}</TabsTrigger>)}
        </TabsList>
        <TabsContent value="policy" className="py-6"><Policy /></TabsContent>
        <TabsContent value="categories" className="py-6"><Categories /></TabsContent>
        <TabsContent value="projects" className="-mx-5 md:-mx-8"><ProjectsAdmin /></TabsContent>
        <TabsContent value="users" className="-mx-5 md:-mx-8"><Users /></TabsContent>
        <TabsContent value="fx" className="py-6"><Fx /></TabsContent>
        <TabsContent value="scim" className="py-6"><Scim /></TabsContent>
        <TabsContent value="notifications" className="py-6"><Notifications /></TabsContent>
        <TabsContent value="queue" className="-mx-5 md:-mx-8"><DeadLetters /></TabsContent>
      </Tabs>
    </div>
  )
}

function Policy() {
  const { data, refetch } = useQuery({ queryKey: ['policies'], queryFn: () => api.policies() })
  const active = data?.find((p) => p.active)
  const [coo, setCoo] = useState('')
  const [travel, setTravel] = useState('')
  const [tol, setTol] = useState('')
  const [note, setNote] = useState('')
  const cfg = active?.config
  const v = (s: string, fb: number) => (s === '' ? fb : toMinor(Number(s), 'USD'))
  const publish = useAction(async (_: void, key) => {
    if (!cfg) throw new Error('No policy loaded')
    const next: PolicyConfig = { ...cfg, coo_threshold_usd_minor: v(coo, cfg.coo_threshold_usd_minor), travel_threshold_usd_minor: v(travel, cfg.travel_threshold_usd_minor), revision_tolerance_pct: tol === '' ? cfg.revision_tolerance_pct : Number(tol) }
    return api.createPolicy({ config: next, note: note.trim() }, { key })
  }, { onSuccess: (p) => { toast({ kind: 'ok', title: `Policy version ${p.version} published`, body: 'Applies to requests submitted from now on.' }); setCoo(''); setTravel(''); setTol(''); setNote(''); void refetch() }, onError: (e) => toast({ kind: 'error', title: 'Could not publish', body: problemText(e) }) })
  if (!data || !cfg) return <RowsSkeleton rows={3} />
  return (
    <div className="grid gap-8 lg:grid-cols-[24rem_1fr]">
      <section className="space-y-4">
        <h2 className="text-[16px]">Publish a new version</h2>
        <p className="text-[13px] text-muted">Current is version {active!.version}. Leave a field empty to keep its value.</p>
        <Field label={`COO threshold (USD), now ${formatUsd(cfg.coo_threshold_usd_minor)}`} htmlFor="p-coo"><Input id="p-coo" inputMode="decimal" className="num" value={coo} onChange={(e) => setCoo(e.target.value)} placeholder={String(cfg.coo_threshold_usd_minor / 100)} /></Field>
        <Field label={`Travel threshold (USD), now ${formatUsd(cfg.travel_threshold_usd_minor)}`} htmlFor="p-tr"><Input id="p-tr" inputMode="decimal" className="num" value={travel} onChange={(e) => setTravel(e.target.value)} placeholder={String(cfg.travel_threshold_usd_minor / 100)} /></Field>
        <Field label={`Revision tolerance (%), now ${cfg.revision_tolerance_pct}`} htmlFor="p-tol"><Input id="p-tol" inputMode="numeric" className="num" value={tol} onChange={(e) => setTol(e.target.value)} placeholder={String(cfg.revision_tolerance_pct)} /></Field>
        <Field label="Note for the record" htmlFor="p-note"><Input id="p-note" value={note} onChange={(e) => setNote(e.target.value)} placeholder="Why this changes" /></Field>
        <Button loading={publish.isPending} disabled={note.trim().length < 3 || (coo === '' && travel === '' && tol === '')} onClick={() => publish.run()}>Publish version {active!.version + 1}</Button>
      </section>
      <section>
        <h2 className="mb-3 text-[16px]">Versions</h2>
        <DataTable caption="Policy versions" rows={data} rowKey={(p) => String(p.version)} initialSort={{ key: 'v', dir: 'desc' }} columns={[
          { key: 'v', header: 'Version', sort: (a, b) => a.version - b.version, cell: (p) => <span className="num font-medium">v{p.version} {p.active && <Badge tone="ok">Active</Badge>}</span> },
          { key: 'from', header: 'Effective', cell: (p) => <span className="num whitespace-nowrap">{formatDateTime(p.effective_from)}</span> },
          { key: 'coo', header: 'COO', align: 'end', cell: (p) => <span className="num">{formatUsd(p.config.coo_threshold_usd_minor)}</span> },
          { key: 'trav', header: 'Travel', align: 'end', cell: (p) => <span className="num">{formatUsd(p.config.travel_threshold_usd_minor)}</span> },
          { key: 'tol', header: 'Tolerance', align: 'end', hideOnMobile: true, cell: (p) => <span className="num">{p.config.revision_tolerance_pct}%</span> },
          { key: 'note', header: 'Note', hideOnMobile: true, cell: (p) => <span className="text-muted">{p.note}{p.created_by_name ? `, ${p.created_by_name}` : ''}</span> },
        ]} />
      </section>
    </div>
  )
}

function Categories() {
  const { data } = useCategories()
  const [rows, setRows] = useState<Category[] | null>(null)
  const list = rows ?? data ?? []
  const [name, setName] = useState('')
  const save = useAction(async (next: Category[], key) => api.replaceCategories(next, { key }), { onSuccess: (r) => { setRows(r); toast({ kind: 'ok', title: 'Categories saved' }) }, onError: (e) => toast({ kind: 'error', title: 'Could not save', body: problemText(e) }) })
  const edit = (i: number, patch: Partial<Category>) => setRows(list.map((c, j) => (j === i ? { ...c, ...patch } : c)))
  return (
    <div className="max-w-3xl space-y-4">
      <p className="text-[13px] text-muted">Finance sends the final list later. Edit it here: new requests use it straight away, old requests keep theirs.</p>
      <ul className="divide-y divide-line border-y border-line">
        {list.map((c, i) => (
          <li key={c.code} className="flex flex-wrap items-center gap-3 py-2.5">
            <Input aria-label={`Name of ${c.name}`} value={c.name} onChange={(e) => edit(i, { name: e.target.value })} className="max-w-xs flex-1" />
            <label className="flex items-center gap-2 text-[13px]"><Toggle checked={c.is_it} onCheckedChange={(v) => edit(i, { is_it: v })} label={`IT review for ${c.name}`} />IT review</label>
            <select aria-label={`Tag required for ${c.name}`} value={c.requires_tag ?? ''} onChange={(e) => edit(i, { requires_tag: (e.target.value || null) as 'project' | 'trip' | null })} className="h-10 rounded-sm border border-line-strong bg-surface px-2 text-[14px]"><option value="">No tag</option><option value="project">Project</option><option value="trip">Trip</option></select>
            <label className="ms-auto flex items-center gap-2 text-[13px]"><Toggle checked={c.active !== false} onCheckedChange={(v) => edit(i, { active: v })} label={`Active ${c.name}`} />Active</label>
          </li>
        ))}
      </ul>
      <div className="flex flex-wrap gap-2">
        <Input aria-label="New category name" placeholder="New category" value={name} onChange={(e) => setName(e.target.value)} className="max-w-xs" />
        <Button variant="secondary" disabled={!name.trim()} onClick={() => { setRows([...list, { code: name.trim().toLowerCase().replace(/[^a-z0-9]+/g, '-'), name: name.trim(), is_it: false, requires_tag: null, active: true }]); setName('') }}>Add category</Button>
        <Button className="ms-auto" loading={save.isPending} disabled={!rows} onClick={() => save.run(list)}>Save categories</Button>
      </div>
    </div>
  )
}

function ProjectsAdmin() {
  const { data, isLoading } = useProjects()
  const [open, setOpen] = useState(false)
  return (
    <div>
      <div className="flex justify-end px-5 py-3 md:px-8"><Button variant="secondary" onClick={() => setOpen(true)}>Add project or trip</Button></div>
      {isLoading ? <RowsSkeleton /> : <DataTable caption="Projects and trips" rows={data ?? []} rowKey={(p) => p.id} columns={projectColumns()} />}
      <AddProject open={open} onOpenChange={setOpen} />
    </div>
  )
}

function Users() {
  const { data, isLoading, refetch } = useUsers()
  const save = useAction(async (v: { id: string; roles: Role[] }, key) => api.updateUser(v.id, { roles: v.roles }, { key }), { onSuccess: () => { toast({ kind: 'ok', title: 'Roles updated' }); void refetch() }, onError: (e) => toast({ kind: 'error', title: 'Could not update', body: problemText(e) }) })
  const [q, setQ] = useState('')
  const rows = (data ?? []).filter((u) => !q || (u.display_name + u.email).toLowerCase().includes(q.toLowerCase()))
  const cols: Column<(typeof rows)[number]>[] = [
    { key: 'name', header: 'Person', sort: (a, b) => a.display_name.localeCompare(b.display_name), cell: (u) => <span><span className="font-medium">{u.display_name}</span><span className="block text-[12px] text-muted">{u.title} · {u.site_name}</span></span> },
    { key: 'dept', header: 'Department', hideOnMobile: true, cell: (u) => u.department_name },
    { key: 'roles', header: 'Roles', cell: (u) => <div className="flex flex-wrap gap-1">{ROLES.map((r) => { const on = u.roles.includes(r); return <button key={r} aria-pressed={on} aria-label={`${r} for ${u.display_name}`} onClick={() => save.run({ id: u.id, roles: on ? u.roles.filter((x) => x !== r) : [...u.roles, r] })} className={`h-7 rounded-[3px] border px-1.5 text-[12px] ${on ? 'border-accent bg-accent-wash text-accent' : 'border-line text-muted hover:border-line-strong'}`}>{r}</button> })}</div> },
  ]
  return (
    <div>
      <div className="px-5 py-3 md:px-8"><Input aria-label="Search people" placeholder="Search people" value={q} onChange={(e) => setQ(e.target.value)} className="max-w-xs" /></div>
      {isLoading ? <RowsSkeleton /> : <DataTable caption="Users and roles" rows={rows} rowKey={(u) => u.id} columns={cols} />}
    </div>
  )
}

function Fx() {
  const { data, refetch } = useQuery({ queryKey: ['fx-admin'], queryFn: () => api.fxRates() })
  const [edit, setEdit] = useState<Record<string, string>>({})
  const save = useAction(async (v: { currency: string; rate: string }, key) => api.putFxRate({ currency: v.currency, usd_per_unit: v.rate, as_of: new Date().toISOString().slice(0, 10) }, { key }), { onSuccess: (_, v) => { toast({ kind: 'ok', title: `${v.currency} rate saved`, body: 'Requests already submitted keep the rate locked at submission.' }); setEdit({}); void refetch() }, onError: (e) => toast({ kind: 'error', title: 'Could not save', body: problemText(e) }) })
  if (!data) return <RowsSkeleton rows={4} />
  return (
    <div className="max-w-2xl space-y-3">
      <p className="text-[13px] text-muted">USD per one unit of local currency. A new rate applies to requests submitted from now on; a rate locked on a request never changes.</p>
      <DataTable caption="Exchange rates" rows={data} rowKey={(r) => r.currency} columns={[
        { key: 'c', header: 'Currency', cell: (r) => <span className="num font-medium">{r.currency}</span> },
        { key: 'r', header: 'USD per unit', align: 'end', cell: (r) => <Input aria-label={`Rate for ${r.currency}`} className="num ms-auto h-9 w-36 text-end" value={edit[r.currency] ?? r.usd_per_unit} onChange={(e) => setEdit({ ...edit, [r.currency]: e.target.value })} disabled={r.currency === 'USD'} /> },
        { key: 'a', header: 'As of', hideOnMobile: true, cell: (r) => <span className="num text-muted">{r.as_of}</span> },
        { key: 's', header: '', align: 'end', cell: (r) => (edit[r.currency] !== undefined && edit[r.currency] !== r.usd_per_unit ? <Button size="sm" onClick={() => save.run({ currency: r.currency, rate: edit[r.currency]! })}>Save</Button> : null) },
      ]} />
    </div>
  )
}

function Scim() {
  const { data } = useQuery({ queryKey: ['scim'], queryFn: () => api.scimStatus() })
  if (!data) return <RowsSkeleton rows={3} />
  return (
    <div className="max-w-3xl space-y-5">
      <dl className="grid grid-cols-2 divide-x divide-line border-y border-line rtl:divide-x-reverse">
        <div className="px-5 py-3"><dt className="eyebrow">Users in directory</dt><dd className="num mt-1 text-[24px]">{data.users_total}</dd></div>
        <div className="px-5 py-3"><dt className="eyebrow">Last sync</dt><dd className="num mt-1 text-[16px]">{data.last_sync_at ? formatDateTime(data.last_sync_at) : 'Never'}</dd></div>
      </dl>
      <p className="text-[13px] text-muted">Endpoint <span className="num rounded-[3px] bg-surface-2 px-1.5 ring-1 ring-line">{data.base_url}</span>, bearer token from the environment. A deprovisioned leaver hands pending approvals to their manager.</p>
      <DataTable caption="Recent SCIM operations" rows={data.recent ?? []} rowKey={(r) => `${r.ts ?? ''}${r.external_id ?? ''}${r.resource ?? ''}`} columns={[
        { key: 'ts', header: 'When', cell: (r) => <span className="num whitespace-nowrap">{r.ts ? formatDateTime(r.ts) : ''}</span> },
        { key: 'op', header: 'Operation', cell: (r) => <span className="num">{r.operation} {r.resource}</span> },
        { key: 'res', header: 'Result', cell: (r) => r.result },
        { key: 'ext', header: 'External id', hideOnMobile: true, cell: (r) => <span className="num text-muted">{r.external_id}</span> },
      ]} empty={<EmptyState title="No SCIM calls yet" />} />
    </div>
  )
}

function Notifications() {
  const { data, refetch } = useQuery({ queryKey: ['notif-settings'], queryFn: () => api.notificationSettings() })
  const deliveries = useQuery({ queryKey: ['notif-deliveries'], queryFn: () => api.adminNotifications().catch(() => []) })
  const [hook, setHook] = useState<string | null>(null)
  const save = useAction(async (_: void, key) => api.putNotificationSettings({ ...data!, teams_webhook_url: hook ?? data?.teams_webhook_url ?? null }, { key }), { onSuccess: () => { toast({ kind: 'ok', title: 'Settings saved' }); void refetch() }, onError: (e) => toast({ kind: 'error', title: 'Could not save', body: problemText(e) }) })
  if (!data) return <RowsSkeleton rows={3} />
  return (
    <div className="grid gap-8 lg:grid-cols-[24rem_1fr]">
      <section className="space-y-4">
        <Field label="Teams webhook URL" htmlFor="n-hook" hint="Approvers get an adaptive card. Leave empty to turn Teams off."><Input id="n-hook" value={hook ?? data.teams_webhook_url ?? ''} onChange={(e) => setHook(e.target.value)} className="num text-[13px]" /></Field>
        <Field label="Email sender" htmlFor="n-from"><Input id="n-from" value={data.email_from ?? ''} readOnly className="num text-[13px]" /></Field>
        <p className="text-[13px] text-muted">Email: {data.smtp_enabled ? 'on, delivered to the demo inbox (Mailpit)' : 'off'}. Reminder and escalation timing come from the policy version.</p>
        <Button loading={save.isPending} disabled={hook === null} onClick={() => save.run()}>Save</Button>
      </section>
      <section className="space-y-6"><div><h2 className="mb-2 text-[16px]">Delivery log</h2>
        <DataTable caption="Notification deliveries" rows={(deliveries.data ?? []).slice(0, 30)} rowKey={(n) => (n.id ?? '') + (n.created_at ?? '')} empty={<p className="text-[13px] text-muted">No notifications yet.</p>} columns={[
          { key: 'w', header: 'When', cell: (n) => <span className="num whitespace-nowrap">{n.created_at ? formatDateTime(n.created_at) : ''}</span> },
          { key: 'ch', header: 'Channel', cell: (n) => <span className="num">{n.channel}</span> },
          { key: 'to', header: 'To', hideOnMobile: true, cell: (n) => n.recipient_name ?? n.recipient },
          { key: 's', header: 'Subject', cell: (n) => <span>{n.subject}{n.error ? <span className="block text-[12px] text-bad">{n.error}</span> : null}</span> },
          { key: 'st', header: 'Status', cell: (n) => <Badge tone={n.status === 'failed' ? 'bad' : n.status === 'read' ? 'ok' : 'neutral'}>{n.status}</Badge> },
        ]} /></div>
        <div><h2 className="mb-2 text-[16px]">Last Teams payload</h2><pre className="num scroll-y max-h-96 overflow-auto rounded-md border border-line bg-surface p-4 text-[12px] leading-relaxed" tabIndex={0} aria-label="Last Teams payload">{JSON.stringify(data.last_teams_payload ?? { note: 'No card sent yet' }, null, 2)}</pre></div></section>
    </div>
  )
}

function DeadLetters() {
  const { data, isLoading, refetch } = useQuery({ queryKey: ['dead-letters'], queryFn: () => api.deadLetters() })
  const replay = useAction(async (id: string, key) => api.replayDeadLetter(id, { key }), { onSuccess: () => { toast({ kind: 'ok', title: 'Replay queued' }); void refetch() }, onError: (e) => toast({ kind: 'error', title: 'Could not replay', body: problemText(e) }) })
  const rebuild = useAction<void, void>(async (_, key) => api.rebuildProjections({ key }), { onSuccess: () => toast({ kind: 'ok', title: 'Dashboards rebuild queued from the event log' }) })
  const renewals = useAction<void, Record<string, unknown>>(async (_, key) => api.runRenewals({ key }), { onSuccess: (r) => toast({ kind: 'ok', title: 'Renewal scan finished', body: JSON.stringify(r) }), onError: (e) => toast({ kind: 'error', title: 'Scan failed', body: problemText(e) }) })
  const esc = useAction<void, Record<string, unknown>>(async (_, key) => api.runEscalations({ key }), { onSuccess: (r) => toast({ kind: 'ok', title: 'Reminder and escalation sweep finished', body: JSON.stringify(r) }), onError: (e) => toast({ kind: 'error', title: 'Sweep failed', body: problemText(e) }) })
  return (
    <div>
      <div className="flex items-center justify-between px-5 py-3 md:px-8"><p className="text-[13px] text-muted">Events that failed after all retries. Replay after the cause is fixed.</p><div className="flex flex-wrap gap-2"><Button variant="secondary" size="sm" loading={renewals.isPending} onClick={() => renewals.run()} data-testid="run-renewals">Run renewal scan</Button><Button variant="secondary" size="sm" loading={esc.isPending} onClick={() => esc.run()} data-testid="run-escalations">Run escalation sweep</Button><Button variant="secondary" size="sm" onClick={() => rebuild.run()}><RefreshCw size={14} />Rebuild dashboards</Button></div></div>
      {isLoading ? <RowsSkeleton rows={3} /> : <DataTable caption="Dead letters" rows={data ?? []} rowKey={(d) => d.id} empty={<EmptyState title="Queue is empty" body="No failed events." />} columns={[
        { key: 'at', header: 'When', cell: (d) => <span className="num whitespace-nowrap">{formatDateTime(d.created_at)}</span> },
        { key: 'c', header: 'Consumer', cell: (d) => <span className="num">{d.consumer}</span> },
        { key: 'e', header: 'Event', hideOnMobile: true, cell: (d) => <span className="num">{d.event_type}</span> },
        { key: 'err', header: 'Error', cell: (d) => <span className="text-bad">{d.error}</span> },
        { key: 'a', header: 'Tries', align: 'end', hideOnMobile: true, cell: (d) => <span className="num">{d.attempts}</span> },
        { key: 'r', header: '', align: 'end', cell: (d) => d.replayed_at ? <Badge tone="ok">Replayed</Badge> : <Button size="sm" variant="secondary" onClick={() => replay.run(d.id)}>Replay</Button> },
      ]} />}
    </div>
  )
}
