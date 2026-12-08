import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { ArrowRight, ShieldCheck } from 'lucide-react'
import { motion, useReducedMotion } from 'motion/react'
import { api } from '@/api'
import { Button } from '@/components/ui/button'
import { Wordmark } from '@/components/ui/logo'
import { useI18n } from '@/lib/i18n'

const lines = ['Request before you spend.', 'Approve from your phone.', 'Every decision on the record.']

export default function SignIn() {
  const { t, lang, setLang } = useI18n()
  const reduce = useReducedMotion()
  const { data: people } = useQuery({ queryKey: ['demo-people'], queryFn: () => api.demoPeople().catch(() => []), staleTime: 300_000 })
  return (
    <div className="grid min-h-dvh bg-bg md:grid-cols-2">
      <section className="relative flex flex-col justify-between border-line px-6 py-6 md:border-e md:px-12 md:py-10">
        <div className="flex items-center justify-between">
          <Wordmark />
          <button className="text-[13px] text-muted hover:text-ink" onClick={() => setLang(lang === 'en' ? 'ar' : 'en')}>{t('lang.toggle')}</button>
        </div>
        <div className="py-14 md:py-0">
          <span className="eyebrow">Orvane Group · Spend approvals</span>
          <h1 className="mt-5 max-w-[14ch] text-[40px] leading-[1.02] tracking-[-0.045em] md:text-[56px]">{t('signin.title')}</h1>
          <p className="mt-5 max-w-md text-[16px] text-ink-2">Raise a request, route it to the right people, and keep the amount honest after approval. One login, no new password.</p>
          <div className="mt-8 flex max-w-sm flex-col gap-3">
            <Button size="lg" onClick={() => api.signIn()} className="justify-between">
              <span className="inline-flex items-center gap-2"><ShieldCheck size={17} strokeWidth={1.5} />{t('signin.sso')}</span>
              <ArrowRight size={17} strokeWidth={1.5} className="flip-rtl" />
            </Button>
            <p className="text-[13px] text-muted">{t('signin.demo')} <Link to="/demo" className="underline underline-offset-4">Open the demo switcher</Link></p>
          </div>
        </div>
        <p className="text-[12px] text-muted">Orvane Group is a fictional company. All data shown is invented.</p>
      </section>
      <section className="relative hidden overflow-hidden bg-surface md:block" aria-hidden>
        <div className="absolute inset-0 grid grid-rows-3 divide-y divide-line">
          {lines.map((l, i) => (
            <motion.div key={l} initial={reduce ? false : { opacity: 0, y: 16 }} animate={{ opacity: 1, y: 0 }} transition={{ delay: 0.15 + i * 0.12, type: 'spring', stiffness: 160, damping: 22 }} className="flex items-end gap-5 px-12 pb-8">
              <span className="num grid size-8 place-items-center rounded-[3px] border border-line-strong text-[13px] text-ink-2">{i + 1}</span>
              <span className="text-[28px] font-medium tracking-[-0.03em] text-heading">{l}</span>
            </motion.div>
          ))}
        </div>
        <RailArt reduce={!!reduce} />
        {people && people.length > 0 && <span className="sr-only">{people.length} demo people available</span>}
      </section>
    </div>
  )
}

function RailArt({ reduce }: { reduce: boolean }) {
  return (
    <svg viewBox="0 0 120 400" className="absolute end-10 top-10 h-[320px] text-line-strong" fill="none">
      {[40, 150, 260, 360].map((y, i) => (
        <g key={y}>
          <motion.rect x="54" y={y - 8} width="16" height="16" rx="2" stroke="currentColor" fill={i < 3 ? 'var(--accent)' : 'none'} initial={reduce ? false : { scale: 0.6, opacity: 0 }} animate={{ scale: 1, opacity: 1 }} transition={{ delay: 0.5 + i * 0.25, type: 'spring', stiffness: 220, damping: 20 }} style={{ transformOrigin: `62px ${y}px` }} />
          {i < 3 && <motion.line x1="62" x2="62" y1={y + 8} y2={[150, 260, 360][i]! - 8} stroke="var(--accent)" strokeWidth="2" initial={reduce ? false : { pathLength: 0 }} animate={{ pathLength: 1 }} transition={{ delay: 0.6 + i * 0.25, duration: 0.5 }} />}
        </g>
      ))}
    </svg>
  )
}
