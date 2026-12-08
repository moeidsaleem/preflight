import { Link } from '@tanstack/react-router'
import { ArrowRight, Plus } from 'lucide-react'
import { motion, useReducedMotion } from 'motion/react'
import { useApprovals, useBrief, useMe, useRequests } from '@/api/hooks'
import { Button } from '@/components/ui/button'
import { Avatar, CountUp, EmptyState, RowsSkeleton, Skeleton, Stat } from '@/components/ui/data'
import { dubaiGreeting } from '@/lib/time'
import { formatUsd } from '@/lib/money'
import { useT } from '@/lib/i18n'
import { RequestRow } from './parts'
import { ConsequenceLine, useQueuedStepIds } from './decision'

export default function Home() {
  const t = useT()
  const reduce = useReducedMotion()
  const { data: me } = useMe()
  const brief = useBrief()
  const waiting = useApprovals('waiting_for_me')
  const mine = useRequests({ scope: 'mine', limit: 8 })
  const queued = useQueuedStepIds()
  const cards = (waiting.data ?? []).filter((c) => !queued.has(c.step.id))
  const sentence = brief.data?.sentence ?? `${dubaiGreeting()}, ${me?.user.display_name.split(' ')[0] ?? ''}.`
  const counts = brief.data?.counts
  return (
    <div>
      <section className="border-b border-line px-5 pb-8 pt-8 md:px-8 md:pb-10 md:pt-10">
        <span className="eyebrow">{t('ui.morningBrief')}</span>
        {brief.isLoading ? <div className="mt-4 min-h-[5.5rem] max-w-3xl space-y-2.5 md:min-h-[7.5rem]"><div className="skeleton h-8 w-full" /><div className="skeleton h-8 w-2/3" /></div> : (
          <motion.h1 key={sentence} initial={reduce ? false : { opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }} transition={{ duration: 0.3 }} className="mt-4 max-w-3xl text-[26px] leading-[1.15] tracking-[-0.03em] md:text-[34px]" data-testid="brief-sentence">
            {sentence}
          </motion.h1>
        )}
        <div className="mt-6 flex flex-wrap gap-2">
          <Button asChild><Link to="/requests/new"><Plus size={16} strokeWidth={1.75} />{t('nav.new')}</Link></Button>
          <Button asChild variant="secondary"><Link to="/inbox">{t('ui.openApprovals')}{cards.length > 0 && <span className="num rounded-[3px] bg-accent px-1.5 text-[11px] text-on-accent">{cards.length}</span>}</Link></Button>
        </div>
      </section>

      {(
        <div className="grid grid-cols-2 divide-x divide-line border-b border-line rtl:divide-x-reverse md:grid-cols-4">
          <Stat label={t('ui.waitingForMe')} value={counts ? <CountUp to={counts.waiting_for_me ?? 0} /> : <Skeleton className="h-7 w-10" />} />
          <Stat label={t('ui.myOpen')} value={counts ? <CountUp to={counts.my_open ?? 0} /> : <Skeleton className="h-7 w-10" />} />
          <Stat label={t('ui.overdue')} value={counts ? <CountUp to={counts.overdue ?? 0} /> : <Skeleton className="h-7 w-10" />} className="max-md:border-t" />
          <Stat label={t('ui.approvedWeek')} value={counts ? <span>USD <CountUp to={counts.approved_this_week_usd_minor ?? 0} format={(n) => formatUsd(n, { compact: true })} /></span> : <Skeleton className="h-7 w-24" />} className="max-md:border-t" />
        </div>
      )}

      <div className="grid grid-cols-[minmax(0,1fr)] md:grid-cols-2 md:divide-x md:divide-line rtl:md:divide-x-reverse">
        <section aria-labelledby="waiting-h">
          <div className="flex items-center justify-between px-5 py-4 md:px-8"><h2 id="waiting-h" className="text-[16px]">{t('home.waiting')}</h2><Link to="/inbox" className="inline-flex items-center gap-1 text-[13px]">{t('ui.allApprovals')} <ArrowRight size={13} className="flip-rtl" /></Link></div>
          {waiting.isLoading ? <RowsSkeleton rows={5} tall /> : cards.length === 0 ? (
            <EmptyState title={t('home.allclear')} body="Nothing is waiting for you right now." />
          ) : (
            <ul className="border-t border-line">
              {cards.slice(0, 5).map((c) => (
                <li key={c.step.id}>
                  <Link to="/requests/$id" params={{ id: c.request.id }} className="block border-b border-line bg-surface px-5 py-4 transition-colors hover:bg-accent-wash md:px-8" style={{ textDecoration: 'none', color: 'inherit' }}>
                    <div className="flex items-start gap-3">
                      <Avatar name={c.request.requester.display_name} />
                      <div className="min-w-0 flex-1">
                        <p className="text-[14px] leading-snug text-ink">{c.sentence}</p>
                        <p className="mt-1 text-[12.5px] text-muted">{c.request.number} · {c.age_hours ? `${Math.round(c.age_hours)} h waiting` : 'new'}{c.on_behalf_of ? ` · on behalf of ${c.on_behalf_of.display_name}` : ''}</p>
                        <ConsequenceLine text={c.consequence} className="mt-2" />
                      </div>
                    </div>
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </section>
        <section aria-labelledby="mine-h" className="max-md:border-t max-md:border-line">
          <div className="flex items-center justify-between px-5 py-4 md:px-8"><h2 id="mine-h" className="text-[16px]">{t('home.mine')}</h2><Link to="/requests" search={{ scope: 'mine' }} className="inline-flex items-center gap-1 text-[13px]">{t('ui.allRequests')} <ArrowRight size={13} className="flip-rtl" /></Link></div>
          {mine.isLoading ? <RowsSkeleton rows={6} /> : (mine.data?.items.length ?? 0) === 0 ? (
            <EmptyState title="No requests yet" body="Raise a request before you spend. It takes about a minute." action={<Button asChild><Link to="/requests/new">{t('nav.new')}</Link></Button>} />
          ) : (
            <div className="border-t border-line">{mine.data!.items.slice(0, 6).map((r) => <RequestRow key={r.id} r={r} />)}</div>
          )}
        </section>
      </div>
    </div>
  )
}
