import * as D from '@radix-ui/react-dialog'
import * as Tip from '@radix-ui/react-tooltip'
import { X } from 'lucide-react'
import { AnimatePresence, motion, useReducedMotion } from 'motion/react'
import type { ReactNode } from 'react'
import { cn } from '@/lib/cn'

export const TooltipProvider = Tip.Provider
export function Tooltip({ label, children, side = 'top' }: { label: ReactNode; children: ReactNode; side?: 'top' | 'bottom' | 'left' | 'right' }) {
  return (
    <Tip.Root delayDuration={250}>
      <Tip.Trigger asChild>{children}</Tip.Trigger>
      <Tip.Portal>
        <Tip.Content side={side} sideOffset={6} className="z-[70] max-w-64 rounded-sm bg-ink px-2 py-1 text-[12px] text-bg">
          {label}
        </Tip.Content>
      </Tip.Portal>
    </Tip.Root>
  )
}

interface DialogProps { open: boolean; onOpenChange: (o: boolean) => void; title: string; description?: string; children: ReactNode; className?: string; footer?: ReactNode }

export function Dialog({ open, onOpenChange, title, description, children, className, footer }: DialogProps) {
  const reduce = useReducedMotion()
  return (
    <D.Root open={open} onOpenChange={onOpenChange}>
      <AnimatePresence>
        {open && (
          <D.Portal forceMount>
            <D.Overlay asChild forceMount>
              <motion.div className="fixed inset-0 z-50 bg-[color-mix(in_srgb,var(--text-1)_45%,transparent)]" initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} transition={{ duration: reduce ? 0 : 0.15 }} />
            </D.Overlay>
            <D.Content asChild forceMount aria-describedby={description ? undefined : undefined}>
              <motion.div
                className={cn('fixed start-1/2 top-1/2 z-50 w-[min(92vw,30rem)] -translate-x-1/2 -translate-y-1/2 rounded-lg border border-line-strong bg-surface p-5 shadow-[var(--shadow-float)] rtl:translate-x-1/2', className)}
                initial={reduce ? { opacity: 0 } : { opacity: 0, scale: 0.97 }}
                animate={{ opacity: 1, scale: 1 }}
                exit={reduce ? { opacity: 0 } : { opacity: 0, scale: 0.98 }}
                transition={{ type: 'spring', stiffness: 520, damping: 38 }}
              >
                <div className="mb-3 flex items-start justify-between gap-4">
                  <div>
                    <D.Title className="text-[17px] font-medium tracking-[-0.01em] text-heading">{title}</D.Title>
                    {description ? <D.Description className="mt-1 text-[13px] text-muted">{description}</D.Description> : <D.Description className="sr-only">{title}</D.Description>}
                  </div>
                  <D.Close aria-label="Close" className="grid size-8 place-items-center rounded-sm text-muted hover:bg-accent-wash"><X size={16} strokeWidth={1.5} /></D.Close>
                </div>
                {children}
                {footer && <div className="mt-5 flex justify-end gap-2">{footer}</div>}
              </motion.div>
            </D.Content>
          </D.Portal>
        )}
      </AnimatePresence>
    </D.Root>
  )
}

/** Bottom sheet on phones, side panel on desktop. Spring-driven. */
export function Sheet({ open, onOpenChange, title, description, children, footer, side = 'end', className }: DialogProps & { side?: 'end' | 'bottom' }) {
  const reduce = useReducedMotion()
  const isBottom = side === 'bottom'
  return (
    <D.Root open={open} onOpenChange={onOpenChange}>
      <AnimatePresence>
        {open && (
          <D.Portal forceMount>
            <D.Overlay asChild forceMount>
              <motion.div className="fixed inset-0 z-50 bg-[color-mix(in_srgb,var(--text-1)_45%,transparent)]" initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} />
            </D.Overlay>
            <D.Content asChild forceMount>
              <motion.div
                className={cn(
                  'fixed z-50 flex flex-col border-line-strong bg-surface shadow-[var(--shadow-float)]',
                  isBottom ? 'inset-x-0 bottom-0 max-h-[88dvh] rounded-t-lg border-t' : 'inset-y-0 end-0 w-[min(100vw,34rem)] border-s max-md:inset-x-0 max-md:bottom-0 max-md:top-auto max-md:max-h-[90dvh] max-md:w-full max-md:rounded-t-lg max-md:border-s-0 max-md:border-t',
                  className,
                )}
                initial={reduce ? { opacity: 0 } : isBottom || window.innerWidth < 768 ? { y: '100%' } : { x: document.dir === 'rtl' ? '-100%' : '100%' }}
                animate={reduce ? { opacity: 1 } : { x: 0, y: 0 }}
                exit={reduce ? { opacity: 0 } : isBottom || window.innerWidth < 768 ? { y: '100%' } : { x: document.dir === 'rtl' ? '-100%' : '100%' }}
                transition={{ type: 'spring', stiffness: 420, damping: 42 }}
              >
                <div className="flex items-start justify-between gap-4 border-b border-line px-5 py-4">
                  <div>
                    <D.Title className="text-[17px] font-medium tracking-[-0.01em] text-heading">{title}</D.Title>
                    {description ? <D.Description className="mt-1 text-[13px] text-muted">{description}</D.Description> : <D.Description className="sr-only">{title}</D.Description>}
                  </div>
                  <D.Close aria-label="Close" className="grid size-8 place-items-center rounded-sm text-muted hover:bg-accent-wash"><X size={16} strokeWidth={1.5} /></D.Close>
                </div>
                <div className="scroll-y flex-1 px-5 py-4">{children}</div>
                {footer && <div className="safe-b flex justify-end gap-2 border-t border-line px-5 pt-3">{footer}</div>}
              </motion.div>
            </D.Content>
          </D.Portal>
        )}
      </AnimatePresence>
    </D.Root>
  )
}
