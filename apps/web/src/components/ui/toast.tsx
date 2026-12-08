import { AnimatePresence, motion, useReducedMotion } from 'motion/react'
import { useSyncExternalStore } from 'react'
import { Check, TriangleAlert, X } from 'lucide-react'

export interface ToastItem { id: number; testId?: string; title: string; body?: string; kind: 'ok' | 'error' | 'info'; duration: number; action?: { label: string; onClick: () => void } }
let items: ToastItem[] = []
let n = 0
const subs = new Set<() => void>()
const emit = () => subs.forEach((f) => f())

export function toast(t: Omit<ToastItem, 'id' | 'duration' | 'kind'> & { kind?: ToastItem['kind']; duration?: number }): number {
  const id = ++n
  items = [...items, { kind: 'info', duration: 4000, ...t, id }]
  emit()
  return id
}
export function dismissToast(id: number) {
  items = items.filter((i) => i.id !== id)
  emit()
}
const subscribe = (f: () => void) => { subs.add(f); return () => { subs.delete(f) } }
const snapshot = () => items

export function Toaster() {
  const list = useSyncExternalStore(subscribe, snapshot, snapshot)
  const reduce = useReducedMotion()
  return (
    <div className="pointer-events-none fixed inset-x-0 bottom-[calc(env(safe-area-inset-bottom)+76px)] z-[80] flex flex-col items-center gap-2 px-4 md:bottom-6 md:items-end md:pe-6" role="region" aria-label="Notifications" aria-live="polite">
      <AnimatePresence initial={false}>
        {list.map((t) => (
          <ToastView key={t.id} t={t} reduce={!!reduce} />
        ))}
      </AnimatePresence>
    </div>
  )
}

function ToastView({ t, reduce }: { t: ToastItem; reduce: boolean }) {
  return (
    <motion.div
      layout={!reduce}
      initial={reduce ? { opacity: 0 } : { opacity: 0, y: 16, scale: 0.98 }}
      animate={{ opacity: 1, y: 0, scale: 1 }}
      exit={{ opacity: 0, transition: { duration: 0.15 } }}
      transition={{ type: 'spring', stiffness: 500, damping: 36 }}
      role={t.kind === 'error' ? 'alert' : 'status'}
      data-testid={t.testId}
      className="pointer-events-auto relative w-full max-w-sm overflow-hidden rounded-md border border-line-strong bg-ink text-bg shadow-[var(--shadow-float)]"
      onAnimationComplete={() => undefined}
    >
      <div className="flex items-start gap-3 px-4 py-3">
        <span className="mt-0.5">{t.kind === 'error' ? <TriangleAlert size={16} strokeWidth={1.5} /> : <Check size={16} strokeWidth={1.75} />}</span>
        <div className="min-w-0 flex-1">
          <p className="text-[14px] font-medium">{t.title}</p>
          {t.body && <p className="mt-0.5 text-[13px] opacity-80">{t.body}</p>}
        </div>
        {t.action && (
          <button className="rounded-sm px-2 py-1 text-[13px] font-medium underline underline-offset-4 hover:opacity-80" onClick={() => { t.action!.onClick(); dismissToast(t.id) }}>
            {t.action.label}
          </button>
        )}
        <button aria-label="Dismiss" className="rounded-sm p-1 opacity-70 hover:opacity-100" onClick={() => dismissToast(t.id)}><X size={14} strokeWidth={1.5} /></button>
      </div>
      {t.duration > 0 && (
        <motion.div className="h-0.5 origin-left bg-on-accent/50 rtl:origin-right" initial={{ scaleX: 1 }} animate={{ scaleX: 0 }} transition={{ duration: reduce ? 0 : t.duration / 1000, ease: 'linear' }} onAnimationComplete={() => dismissToast(t.id)} />
      )}
      {t.duration > 0 && reduce && <Timer id={t.id} ms={t.duration} />}
    </motion.div>
  )
}

function Timer({ id, ms }: { id: number; ms: number }) {
  useTimeout(() => dismissToast(id), ms)
  return null
}
import { useEffect } from 'react'
function useTimeout(fn: () => void, ms: number) {
  useEffect(() => { const h = setTimeout(fn, ms); return () => clearTimeout(h) }, [fn, ms])
}
