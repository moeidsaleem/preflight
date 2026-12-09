import { useQuery } from '@tanstack/react-query'
import { Link, useNavigate, useSearch } from '@tanstack/react-router'
import { Globe2, Map as MapIcon } from 'lucide-react'
import { lazy, Suspense, useEffect, useMemo, useRef, useState } from 'react'
import { api } from '@/api'
import type { DashboardSummary, SpendMap } from '@/api/types'
import { Button } from '@/components/ui/button'
import { CountUp, DataTable, EmptyState, PageHeader, Skeleton, Stat, type Column } from '@/components/ui/data'
import { cn } from '@/lib/cn'
import { formatUsd } from '@/lib/money'

const SpendMap3D = lazy(() => import('./spend-map-3d'))

type Group = 'department' | 'project' | 'trip' | 'category' | 'site'
const GROUPS: [Group, string][] = [['department', 'Department'], ['project', 'Project'], ['trip', 'Trip'], ['category', 'Category'], ['site', 'Site']]

export function lowPower(): boolean {
  const n = navigator as Navigator & { deviceMemory?: number; connection?: { saveData?: boolean } }
  return window.matchMedia('(prefers-reduced-motion: reduce)').matches || (n.hardwareConcurrency ?? 8) <= 2 || (n.deviceMemory ?? 8) <= 2 || !!n.connection?.saveData
}
function hasWebGL(): boolean {
  try { const c = document.createElement('canvas'); return !!(c.getContext('webgl2') || c.getContext('webgl')) } catch { return false }
}

export default function Dashboard() {
  const { group = 'department' } = useSearch({ from: '/app/dashboard' })
  const nav = useNavigate({ from: '/dashboard' })
  const { data, isLoading } = useQuery({ queryKey: ['dashboard', group], queryFn: () => api.dashboard({ group_by: group }) })
  const map = useQuery({ queryKey: ['dashboard', 'map'], queryFn: () => api.spendMap() })
  const t = data?.totals
  const cols: Column<DashboardSummary['breakdown'][number]>[] = [
    { key: 'label', header: GROUPS.find((g) => g[0] === group)![1], sort: (a, b) => a.label.localeCompare(b.label), cell: (r) => <Link to="/requests" search={(r.filter ?? {}) as never} className="font-medium">{r.label}</Link> },
    { key: 'count', header: 'Requests', align: 'end', sort: (a, b) => a.count - b.count, cell: (r) => <span className="num">{r.count}</span> },
    { key: 'approved', header: 'Approved (USD)', align: 'end', hideOnMobile: true, sort: (a, b) => (a.approved_usd_minor ?? 0) - (b.approved_usd_minor ?? 0), cell: (r) => <span className="num">{formatUsd(r.approved_usd_minor ?? 0)}</span> },
    { key: 'total', header: 'Total (USD)', align: 'end', sort: (a, b) => a.total_usd_minor - b.total_usd_minor, cell: (r) => <span className="num">{formatUsd(r.total_usd_minor)}</span> },
  ]
  const maxRow = Math.max(1, ...(data?.breakdown ?? []).map((r) => r.total_usd_minor))
  return (
    <div data-testid="dashboard">
      <PageHeader eyebrow="Spend overview" title="Dashboard" sub="What we are spending, where, and what is waiting. Every figure links to the requests behind it, and every chart has a table." />
      <div className="grid grid-cols-2 divide-x divide-line border-b border-line rtl:divide-x-reverse md:grid-cols-4">
        <Stat label="In review" value={isLoading ? <Skeleton className="h-8 w-24" /> : <span>USD <CountUp to={t?.pending_usd_minor ?? 0} format={(n) => formatUsd(n, { compact: true })} /></span>} />
        <Stat label="Approved" value={isLoading ? <Skeleton className="h-8 w-24" /> : <span>USD <CountUp to={t?.approved_usd_minor ?? 0} format={(n) => formatUsd(n, { compact: true })} /></span>} />
        <Stat label="Paid" value={isLoading ? <Skeleton className="h-8 w-24" /> : <span>USD <CountUp to={t?.paid_usd_minor ?? 0} format={(n) => formatUsd(n, { compact: true })} /></span>} className="max-md:border-t" />
        <Stat label="Median time to approve" value={isLoading ? <Skeleton className="h-8 w-16" /> : <span>{(t?.median_hours_to_approve ?? 0).toFixed(0)} h</span>} sub={`${t?.overdue_count ?? 0} overdue`} className="max-md:border-t" />
      </div>

      <section aria-labelledby="by-h" className="border-b border-line">
        <div className="flex flex-wrap items-center justify-between gap-3 px-5 pt-4 md:px-8"><h2 id="by-h" className="text-[16px]">Spend by</h2></div>
        <div className="flex gap-5 overflow-x-auto border-b border-line px-5 md:px-8" role="group" aria-label="Group spend by">
          {GROUPS.map(([v, l]) => (
            <button key={v} aria-pressed={group === v} onClick={() => void nav({ search: { group: v } })} className="-mb-px inline-flex h-10 shrink-0 items-center border-b-2 border-transparent text-[14px] text-muted hover:text-ink aria-pressed:border-accent aria-pressed:text-ink max-md:h-11">{l}</button>
          ))}
        </div>
        <div className="grid lg:grid-cols-2 lg:divide-x lg:divide-line rtl:lg:divide-x-reverse">
          <div className="min-h-[22rem] px-5 py-5 md:px-8" role="img" aria-label={data?.aria_summary ?? 'Spend breakdown chart'}>
            {isLoading ? <Skeleton className="h-40" /> : (data?.breakdown.length ?? 0) === 0 ? <EmptyState title="No spend in this view" /> : (
              <ul className="space-y-3">
                {data!.breakdown.slice(0, 8).map((r) => (
                  <li key={r.key}><div className="mb-1 flex justify-between text-[13px]"><span className="truncate">{r.label}</span><span className="num text-muted">USD {formatUsd(r.total_usd_minor)}</span></div><div className="h-2 rounded-[1px] bg-line"><div className="h-full rounded-[1px] bg-accent transition-[width] duration-200" style={{ width: `${(r.total_usd_minor / maxRow) * 100}%` }} /></div></li>
                ))}
              </ul>
            )}
          </div>
          <div className="min-h-[22rem] min-w-0 max-lg:border-t max-lg:border-line">
            <DataTable caption={`Spend by ${group}`} columns={cols} rows={data?.breakdown ?? []} rowKey={(r) => r.key} initialSort={{ key: 'total', dir: 'desc' }} />
          </div>
        </div>
      </section>

      <Trend data={data} />
      <SpendMapSection map={map.data} loading={map.isLoading} />
    </div>
  )
}

function Trend({ data }: { data?: DashboardSummary }) {
  const s = data?.series ?? []
  const max = Math.max(1, ...s.flatMap((p) => [p.approved_usd_minor, p.paid_usd_minor]))
  const [table, setTable] = useState(false)
  if (!s.length) return <section aria-label="Trend" className="min-h-[17rem] border-b border-line px-5 py-5 md:px-8"><Skeleton className="h-6 w-48" /><Skeleton className="mt-6 h-40 w-full max-w-3xl" /></section>
  const W = 560, H = 160, pad = 24, bw = (W - pad * 2) / s.length
  return (
    <section aria-labelledby="trend-h" className="min-h-[17rem] border-b border-line px-5 py-5 md:px-8">
      <div className="mb-3 flex items-center justify-between"><h2 id="trend-h" className="text-[16px]">Trend, last six months</h2><Button size="sm" variant="ghost" onClick={() => setTable((v) => !v)}>{table ? 'Show chart' : 'Show as table'}</Button></div>
      {table ? (
        <DataTable caption="Monthly approved and paid spend" rows={s} rowKey={(p) => p.month} columns={[{ key: 'm', header: 'Month', cell: (p) => <span className="num">{p.month.slice(0, 7)}</span> }, { key: 'a', header: 'Approved (USD)', align: 'end', cell: (p) => <span className="num">{formatUsd(p.approved_usd_minor)}</span> }, { key: 'p', header: 'Paid (USD)', align: 'end', cell: (p) => <span className="num">{formatUsd(p.paid_usd_minor)}</span> }]} />
      ) : (
        <svg viewBox={`0 0 ${W} ${H + 24}`} role="img" aria-label={`Approved and paid spend by month. Latest month approved USD ${formatUsd(s[s.length - 1]!.approved_usd_minor)}.`} className="w-full max-w-3xl">
          {[0.25, 0.5, 0.75, 1].map((g) => <line key={g} x1={pad} x2={W - pad} y1={H - H * g * 0.9} y2={H - H * g * 0.9} stroke="var(--line)" />)}
          {s.map((p, i) => {
            const x = pad + i * bw
            const ha = (p.approved_usd_minor / max) * H * 0.9
            const hp = (p.paid_usd_minor / max) * H * 0.9
            return (
              <g key={p.month}>
                <rect x={x + bw * 0.14} y={H - ha} width={bw * 0.34} height={ha} rx="1.5" fill="var(--accent)" />
                <rect x={x + bw * 0.52} y={H - hp} width={bw * 0.34} height={hp} rx="1.5" fill="var(--accent-soft)" />
                <text x={x + bw / 2} y={H + 16} textAnchor="middle" className="num" fontSize="11" fill="var(--text-3)">{p.month.slice(5, 7)}/{p.month.slice(2, 4)}</text>
              </g>
            )
          })}
        </svg>
      )}
      <p className="mt-2 flex gap-4 text-[12px] text-muted"><span className="inline-flex items-center gap-1.5"><span className="size-2.5 rounded-[1px] bg-accent" />Approved</span><span className="inline-flex items-center gap-1.5"><span className="size-2.5 rounded-[1px] bg-accent-soft" />Paid</span></p>
    </section>
  )
}

function FlatMap({ data, selected, onSelect }: { data: SpendMap; selected: string | null; onSelect: (id: string | null) => void }) {
  const lon0 = 10, lon1 = 70, lat0 = 32, lat1 = -30
  const X = (lon: number) => ((lon - lon0) / (lon1 - lon0)) * 100
  const Y = (lat: number) => ((lat - lat0) / (lat1 - lat0)) * 100
  const max = Math.max(1, ...data.sites.map((s) => s.total_usd_minor))
  const pos = new Map(data.sites.map((s) => [s.site.id, [X(s.site.lon), Y(s.site.lat)] as const]))
  return (
    <svg viewBox="0 0 100 100" preserveAspectRatio="xMidYMid meet" className="h-full w-full" aria-hidden>
      {[0, 25, 50, 75, 100].map((g) => <g key={g}><line x1={g} x2={g} y1="0" y2="100" stroke="var(--line)" strokeWidth="0.15" /><line y1={g} y2={g} x1="0" x2="100" stroke="var(--line)" strokeWidth="0.15" /></g>)}
      {data.links.map((l, i) => { const a = pos.get(l.from_site_id), b = pos.get(l.to_site_id); return a && b ? <path key={i} d={`M${a[0]} ${a[1]} Q ${(a[0] + b[0]) / 2} ${Math.min(a[1], b[1]) - 14} ${b[0]} ${b[1]}`} fill="none" stroke="var(--accent)" strokeOpacity="0.55" strokeWidth={0.3 + 0.8 * (l.usd_minor / max)} /> : null })}
      {data.sites.map((s) => { const p = pos.get(s.site.id)!; const r = 1 + 2.6 * Math.sqrt(s.total_usd_minor / max); const on = selected === s.site.id; return (
        <g key={s.site.id} onClick={() => onSelect(on ? null : s.site.id)} style={{ cursor: 'pointer' }}>
          {s.site.is_hq ? <rect x={p[0] - r} y={p[1] - r} width={r * 2} height={r * 2} fill="var(--text-1)" /> : <circle cx={p[0]} cy={p[1]} r={r} fill={on ? 'var(--text-1)' : 'var(--accent)'} />}
          <text x={p[0] + r + 1} y={p[1] + 1} fontSize="2.6" fill="var(--text-1)">{s.site.name}</text>
        </g>) })}
    </svg>
  )
}

function SpendMapSection({ map, loading }: { map?: SpendMap; loading: boolean }) {
  const [selected, setSelected] = useState<string | null>(null)
  const [mode, setMode] = useState<'3d' | 'flat'>('flat')
  const [capable, setCapable] = useState(false)
  const holder = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (lowPower() || !hasWebGL() || !map) return
    const el = holder.current
    if (!el) return
    let idle: number | undefined
    const io = new IntersectionObserver((e) => {
      if (!e[0]?.isIntersecting) return
      io.disconnect()
      // Load three.js only once the map is on screen and the main thread is quiet.
      const go = () => { setCapable(true); setMode('3d') }
      idle = (typeof window.requestIdleCallback === 'function' ? window.requestIdleCallback(go, { timeout: 1500 }) : window.setTimeout(go, 400)) as number
    }, { rootMargin: '0px' })
    io.observe(el)
    return () => { io.disconnect(); if (idle !== undefined) { if (typeof window.cancelIdleCallback === 'function') window.cancelIdleCallback(idle); window.clearTimeout(idle) } }
  }, [map])
  const rows = useMemo(() => [...(map?.sites ?? [])].sort((a, b) => b.total_usd_minor - a.total_usd_minor), [map])
  const cols: Column<(typeof rows)[number]>[] = [
    { key: 'site', header: 'Site', sort: (a, b) => a.site.name.localeCompare(b.site.name), cell: (r) => <span className="font-medium">{r.site.name}{r.site.is_hq && <span className="ms-2 text-[12px] font-normal text-muted">HQ</span>}</span> },
    { key: 'cur', header: 'Currency', hideOnMobile: true, cell: (r) => <span className="num">{r.site.currency}</span> },
    { key: 'n', header: 'Requests', align: 'end', sort: (a, b) => a.request_count - b.request_count, cell: (r) => <span className="num">{r.request_count}</span> },
    { key: 'p', header: 'Pending', align: 'end', hideOnMobile: true, cell: (r) => <span className="num">{r.pending_count ?? 0}</span> },
    { key: 'usd', header: 'Total (USD)', align: 'end', sort: (a, b) => a.total_usd_minor - b.total_usd_minor, cell: (r) => <span className="num">{formatUsd(r.total_usd_minor)}</span> },
  ]
  const total = rows.reduce((a, r) => a + r.total_usd_minor, 0)
  return (
    <section aria-labelledby="map-h" className="pb-6">
      <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-4 md:px-8">
        <div><h2 id="map-h" className="text-[16px]">Living spend map</h2><p className="text-[13px] text-muted">HQ, sites, and the projects and trips linked to them. The table is the same data.</p></div>
        {capable && <div className="flex gap-1" role="group" aria-label="Map view"><Button size="sm" variant={mode === '3d' ? 'primary' : 'secondary'} aria-pressed={mode === '3d'} onClick={() => setMode('3d')}><Globe2 size={14} />3D</Button><Button size="sm" variant={mode === 'flat' ? 'primary' : 'secondary'} aria-pressed={mode === 'flat'} onClick={() => setMode('flat')}><MapIcon size={14} />Flat</Button></div>}
      </div>
      <div className="grid lg:grid-cols-2 lg:divide-x lg:divide-line rtl:lg:divide-x-reverse border-y border-line">
        <div ref={holder} className={cn('relative h-[22rem] overflow-hidden bg-surface lg:h-[26rem]', loading && 'skeleton')} data-testid="spend-map" data-mode={mode} data-motion={mode === '3d' ? 'full' : 'reduced'} data-total-usd-minor={total}>
          {map && selected && (() => { const r = map.sites.find((x) => x.site.id === selected); return r ? <div className="pointer-events-none absolute start-3 top-3 z-10 rounded-sm border border-line-strong bg-surface px-3 py-2 text-[13px]" role="status"><p className="font-medium">{r.site.name}</p><p className="num text-muted">USD {formatUsd(r.total_usd_minor)} · {r.request_count} requests</p></div> : null })()}
          {map && mode === '3d' && <ul className="absolute bottom-3 start-3 z-10 flex max-w-[70%] flex-wrap gap-1.5" aria-label="Sites on the map">{map.sites.map((r) => <li key={r.site.id}><button onClick={() => setSelected((s) => (s === r.site.id ? null : r.site.id))} aria-pressed={selected === r.site.id} className={cn('h-7 rounded-[3px] border px-2 text-[12px]', selected === r.site.id ? 'border-ink bg-ink text-bg' : 'border-line-strong bg-surface hover:bg-accent-wash')}>{r.site.code}</button></li>)}</ul>}
          {map && (mode === '3d' && capable ? <Suspense fallback={<div className="grid h-full place-items-center text-[13px] text-muted">Loading map</div>}><SpendMap3D data={map} selected={selected} onSelect={setSelected} /></Suspense> : <FlatMap data={map} selected={selected} onSelect={setSelected} />)}
        </div>
        <div className="min-w-0 max-lg:border-t max-lg:border-line">
          <div data-testid="spend-map-table" data-total-usd-minor={total}><DataTable caption="Spend by site, same data as the map" rows={rows} rowKey={(r) => r.site.id} columns={cols} initialSort={{ key: 'usd', dir: 'desc' }} onRowClick={(r) => setSelected((s) => (s === r.site.id ? null : r.site.id))} /></div>
          <p className="num border-t border-line px-4 py-2.5 text-[13px] text-muted" data-testid="map-total">Total across sites: USD {formatUsd(total)}</p>
        </div>
      </div>
    </section>
  )
}
