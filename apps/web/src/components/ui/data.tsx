import { ArrowDown, ArrowUp, Check, CircleDashed, CircleDot, Clock, CornerDownRight, X as XIcon } from 'lucide-react'
import * as AV from '@radix-ui/react-avatar'
import { animate, useReducedMotion } from 'motion/react'
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { cn } from '@/lib/cn'
import { formatNumber, formatUsd, splitAmount } from '@/lib/money'
import type { Money, RequestStatus } from '@/api/types'
import { useT } from '@/lib/i18n'
import { bootDone } from '@/lib/time'

/* ---------- Badge ---------- */
type Tone = 'neutral' | 'accent' | 'ok' | 'warn' | 'bad'
const tones: Record<Tone, string> = {
  neutral: 'bg-surface-2 text-ink-2 border-line-strong',
  accent: 'bg-accent-wash text-accent border-accent-soft',
  ok: 'bg-ok-wash text-ok border-ok/30',
  warn: 'bg-warn-wash text-warn border-warn/30',
  bad: 'bg-bad-wash text-bad border-bad/30',
}
export function Badge({ tone = 'neutral', children, icon, className }: { tone?: Tone; children: ReactNode; icon?: ReactNode; className?: string }) {
  return (
    <span className={cn('inline-flex h-[22px] items-center gap-1.5 rounded-[3px] border px-1.5 text-[12px] font-medium whitespace-nowrap', tones[tone], className)}>
      {icon}
      {children}
    </span>
  )
}

const statusTone: Record<RequestStatus, [Tone, ReactNode]> = {
  draft: ['neutral', <CircleDashed key="i" size={12} />],
  submitted: ['accent', <Clock key="i" size={12} />],
  in_review: ['accent', <CircleDot key="i" size={12} />],
  changes_requested: ['warn', <CornerDownRight key="i" size={12} />],
  approved: ['ok', <Check key="i" size={12} strokeWidth={2} />],
  revision_pending: ['warn', <Clock key="i" size={12} />],
  invoiced: ['accent', <Check key="i" size={12} strokeWidth={2} />],
  paid: ['ok', <Check key="i" size={12} strokeWidth={2} />],
  closed: ['neutral', <Check key="i" size={12} />],
  rejected: ['bad', <XIcon key="i" size={12} strokeWidth={2} />],
  withdrawn: ['neutral', <XIcon key="i" size={12} />],
  cancelled: ['neutral', <XIcon key="i" size={12} />],
}
export function StatusBadge({ status }: { status: RequestStatus }) {
  const t = useT()
  const [tone, icon] = statusTone[status]
  return <Badge tone={tone} icon={icon}>{t(`status.${status}`)}</Badge>
}

/* ---------- Numbered badge ---------- */
export function NumBadge({ n, active, className }: { n: number | string; active?: boolean; className?: string }) {
  return (
    <span className={cn('num grid size-6 shrink-0 place-items-center rounded-[3px] border text-[12px]', active ? 'border-ink bg-ink text-bg' : 'border-line-strong text-ink-2', className)}>{n}</span>
  )
}

/* ---------- Avatar ---------- */
const initials = (name: string) => name.split(/\s+/).map((p) => p[0]).slice(0, 2).join('').toUpperCase()
export function Avatar({ name, size = 28, className }: { name: string; size?: number; className?: string }) {
  return (
    <AV.Root className={cn('inline-grid shrink-0 place-items-center overflow-hidden rounded-[3px] border border-line-strong bg-accent-wash align-middle text-ink-2', className)} style={{ width: size, height: size, fontSize: Math.round(size * 0.38) }} title={name}>
      <AV.Fallback className="font-medium tracking-tight" aria-hidden>{initials(name)}</AV.Fallback>
    </AV.Root>
  )
}

/* ---------- Amount ---------- */
export function Amount({ money, usd, size = 'md', showUsd = false, className }: { money?: Money; usd?: number; size?: 'sm' | 'md' | 'lg' | 'xl'; showUsd?: boolean; className?: string }) {
  const sizes = { sm: 'text-[13px]', md: 'text-[14px]', lg: 'text-[20px]', xl: 'text-[32px] tracking-[-0.03em]' }
  if (!money) {
    return <bdi dir="ltr" className={cn('num inline-block whitespace-nowrap', sizes[size], className)}>USD {formatUsd(usd ?? 0)}</bdi>
  }
  const { whole, frac } = splitAmount(money.amount_minor, money.currency)
  return (
    <span className={cn('inline-flex flex-col items-end leading-tight', className)}>
      <bdi dir="ltr" className={cn('num inline-block whitespace-nowrap', sizes[size])}>
        <span className="text-muted">{money.currency}</span> {whole}
        {frac && <span className="text-[0.72em] text-ink-2 align-baseline">{frac}</span>}
      </bdi>
      {showUsd && money.currency !== 'USD' && usd !== undefined && (
        <bdi dir="ltr" className="num text-[12px] text-muted">USD {formatUsd(usd)}</bdi>
      )}
    </span>
  )
}
export const plainAmount = (m: Money) => `${m.currency} ${formatNumber(m.amount_minor, m.currency)}`

/* ---------- CountUp: totals settle with a short roll; no animation when motion is reduced ---------- */
export function CountUp({ to, format = (n) => Math.round(n).toLocaleString('en-US') }: { to: number; format?: (n: number) => string }) {
  // Automated browsers get the final number at once so scripted checks never read a half-rolled value.
  const reduce = useReducedMotion() || (typeof navigator !== 'undefined' && navigator.webdriver)
  const [v, setV] = useState(reduce ? to : 0)
  const from = useRef(reduce ? to : 0)
  useEffect(() => {
    if (reduce) { setV(to); from.current = to; return }
    const c = animate(from.current, to, { duration: 0.28, ease: [0.22, 1, 0.36, 1], onUpdate: (n) => { from.current = n; setV(n) } })
    return () => c.stop()
  }, [to, reduce])
  return <span data-value={to}>{format(v)}</span>
}

/* ---------- Stat ---------- */
export function Stat({ label, value, sub, className }: { label: string; value: ReactNode; sub?: ReactNode; className?: string }) {
  return (
    <div className={cn('flex min-h-[6.5rem] flex-col gap-1 border-line px-5 py-4', className)}>
      <span className="eyebrow">{label}</span>
      <span className="num whitespace-nowrap text-[22px] font-medium tracking-[-0.03em] text-heading md:text-[28px]">{value}</span>
      {sub && <span className="text-[12px] text-muted">{sub}</span>}
    </div>
  )
}

/* ---------- Skeleton ---------- */
export function Skeleton({ className }: { className?: string }) {
  return <div className={cn('skeleton h-4 w-full', className)} aria-hidden />
}
export function RowsSkeleton({ rows = 5, tall = false }: { rows?: number; tall?: boolean }) {
  return (
    <div className="divide-y divide-line" role="status" aria-label="Loading">
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className={cn('flex items-center gap-4 px-5 py-4', tall && 'min-h-[7.25rem] items-start')}>
          <Skeleton className="size-7" />
          <div className="flex-1 space-y-2"><Skeleton className="h-3.5 w-2/3" /><Skeleton className="h-3 w-1/3" /></div>
          <Skeleton className="h-4 w-20" />
        </div>
      ))}
    </div>
  )
}

/* ---------- Empty state ---------- */
export function EmptyState({ title, body, action, art }: { title: string; body?: string; action?: ReactNode; art?: ReactNode }) {
  return (
    <div className="flex flex-col items-center gap-3 px-6 py-14 text-center">
      {art ?? <EmptyArt />}
      <h3 className="text-[17px] text-heading">{title}</h3>
      {body && <p className="max-w-sm text-[14px] text-muted">{body}</p>}
      {action}
    </div>
  )
}
function EmptyArt() {
  return (
    <svg width="72" height="72" viewBox="0 0 72 72" fill="none" aria-hidden className="text-line-strong">
      <rect x="8.5" y="8.5" width="55" height="55" rx="3" stroke="currentColor" />
      <path d="M8 36h56M36 8v56" stroke="currentColor" strokeDasharray="2 3" />
      <rect x="28" y="28" width="16" height="16" rx="2" fill="var(--accent)" />
      <path d="M32 36.500l3 3 5-6" stroke="var(--on-accent)" strokeWidth="1.600" strokeLinecap="square" />
    </svg>
  )
}

/* ---------- Table ---------- */
export interface Column<T> {
  key: string
  header: ReactNode
  cell: (row: T) => ReactNode
  sort?: (a: T, b: T) => number
  align?: 'start' | 'end'
  className?: string
  hideOnMobile?: boolean
}
export function DataTable<T>({ columns, rows, rowKey, onRowClick, caption, empty, initialSort, dense = true, rowTestId }: { rowTestId?: string; columns: Column<T>[]; rows: T[]; rowKey: (r: T) => string; onRowClick?: (r: T) => void; caption: string; empty?: ReactNode; initialSort?: { key: string; dir: 'asc' | 'desc' }; dense?: boolean }) {
  const [sort, setSort] = useState(initialSort ?? null)
  const sorted = useMemo(() => {
    if (!sort) return rows
    const col = columns.find((c) => c.key === sort.key)
    if (!col?.sort) return rows
    const out = [...rows].sort(col.sort)
    return sort.dir === 'desc' ? out.reverse() : out
  }, [rows, sort, columns])
  if (rows.length === 0 && empty) return <>{empty}</>
  return (
    <div className="scroll-y overflow-x-auto">
      <table className="w-full border-collapse text-[14px]">
        <caption className="sr-only">{caption}</caption>
        <thead>
          <tr className="border-b border-line-strong text-[12px] text-muted">
            {columns.map((c) => {
              const active = sort?.key === c.key
              return (
                <th key={c.key} scope="col" aria-sort={active ? (sort!.dir === 'asc' ? 'ascending' : 'descending') : c.sort ? 'none' : undefined} className={cn('px-4 py-2 font-medium', c.align === 'end' ? 'text-end' : 'text-start', c.hideOnMobile && 'max-md:hidden', c.className)}>
                  {c.sort ? (
                    <button className={cn('inline-flex items-center gap-1 hover:text-ink', c.align === 'end' && 'flex-row-reverse')} onClick={() => setSort(active && sort!.dir === 'asc' ? { key: c.key, dir: 'desc' } : { key: c.key, dir: 'asc' })}>
                      {c.header}
                      {active ? (sort!.dir === 'asc' ? <ArrowUp size={12} /> : <ArrowDown size={12} />) : <span className="w-3" />}
                    </button>
                  ) : c.header}
                </th>
              )
            })}
          </tr>
        </thead>
        <tbody>
          {sorted.map((r) => (
            <tr
              key={rowKey(r)}
              data-testid={rowTestId}
              tabIndex={onRowClick ? 0 : undefined}
              onClick={() => onRowClick?.(r)}
              onKeyDown={(e) => { if (onRowClick && (e.key === 'Enter')) onRowClick(r) }}
              className={cn('border-b border-line transition-colors', onRowClick && 'cursor-pointer hover:bg-accent-wash focus-visible:bg-accent-wash')}
            >
              {columns.map((c) => (
                <td key={c.key} className={cn('px-4', dense ? 'py-2.5' : 'py-4', c.align === 'end' ? 'text-end' : 'text-start', c.hideOnMobile && 'max-md:hidden', c.className)}>{c.cell(r)}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

export function PageHeader({ eyebrow, title, actions, sub }: { eyebrow?: string; title: ReactNode; actions?: ReactNode; sub?: ReactNode }) {
  useEffect(() => { bootDone() }, [])
  return (
    <header className="flex flex-wrap items-end justify-between gap-4 border-b border-line px-5 pb-5 pt-6 md:px-8">
      <div className="space-y-2">
        {eyebrow && <span className="eyebrow">{eyebrow}</span>}
        <h1>{title}</h1>
        {sub && <p className="max-w-2xl text-[14px] text-muted">{sub}</p>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
    </header>
  )
}

export function Panel({ title, action, children, className }: { title?: ReactNode; action?: ReactNode; children: ReactNode; className?: string }) {
  return (
    <section className={cn('border-b border-line', className)}>
      {(title || action) && (
        <div className="flex items-center justify-between gap-3 px-5 py-3 md:px-8">
          {title && <h2 className="text-[15px]">{title}</h2>}
          {action}
        </div>
      )}
      {children}
    </section>
  )
}
