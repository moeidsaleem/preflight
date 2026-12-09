import { useQuery } from '@tanstack/react-query'
import { api } from '@/api'
import { cn } from '@/lib/cn'

/** True when the server runs in demo mode. `demo_mode` comes from /version; until it ships, an AI reader in demo mode says the same thing. */
export function useDemoMode(): boolean {
  const { data } = useQuery({ queryKey: ['version'], queryFn: () => api.version(), staleTime: Infinity, retry: false })
  return data?.demo_mode ?? data?.ai_mode === 'demo'
}

/** A quiet line on every screen, so nobody mistakes the reviewer environment for a production system. */
export function DemoChip({ className }: { className?: string }) {
  const demo = useDemoMode()
  if (!demo) return null
  return (
    <p className={cn('flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[12px] text-muted', className)} data-testid="demo-banner">
      <span className="inline-flex items-center gap-1.5 font-medium text-ink-2"><span className="size-1.5 rounded-full bg-warn" aria-hidden />Reviewer demo environment</span>
      <span>Demo mode adds the people switcher, sample AI readings of uploaded documents and invented seeded data.</span>
    </p>
  )
}
