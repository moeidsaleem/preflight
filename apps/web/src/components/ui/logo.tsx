import { cn } from '@/lib/cn'

/** Preflight mark: a square with a P drawn as a single stroke and a small check tick. */
export function LogoMark({ size = 24, className }: { size?: number; className?: string }) {
  return (
    <svg width={size} height={size} viewBox="0 0 32 32" className={cn('shrink-0', className)} role="img" aria-label="Preflight">
      <rect width="32" height="32" rx="3" fill="var(--accent)" />
      <path d="M9.5 23.5V8.5h8c3.100 0 4.900 1.700 4.900 4.300s-1.800 4.300-4.900 4.300h-3.800" fill="none" stroke="var(--on-accent)" strokeWidth="2.200" strokeLinecap="square" />
      <path d="M18.500 22.200l2.400 2.400 4.100-4.600" fill="none" stroke="var(--accent-soft)" strokeWidth="1.800" strokeLinecap="square" />
    </svg>
  )
}

export function Wordmark({ className }: { className?: string }) {
  return (
    <span className={cn('inline-flex items-center gap-2.5', className)}>
      <LogoMark size={22} />
      <span className="text-[17px] font-medium tracking-[-0.03em] text-heading">Preflight</span>
    </span>
  )
}
