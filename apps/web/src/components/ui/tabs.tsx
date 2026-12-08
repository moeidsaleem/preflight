import * as T from '@radix-ui/react-tabs'
import { cn } from '@/lib/cn'
import type { ReactNode } from 'react'

export const Tabs = T.Root
export function TabsList({ children, className, label }: { children: ReactNode; className?: string; label: string }) {
  return <T.List aria-label={label} className={cn('scroll-y flex gap-5 overflow-x-auto border-b border-line', className)}>{children}</T.List>
}
export function TabsTrigger({ value, children, count }: { value: string; children: ReactNode; count?: number }) {
  return (
    <T.Trigger value={value} className="-mb-px inline-flex h-10 shrink-0 items-center gap-2 border-b-2 border-transparent text-[14px] text-muted transition-colors hover:text-ink data-[state=active]:border-accent data-[state=active]:text-ink max-md:h-11">
      {children}
      {count !== undefined && <span className="num rounded-[2px] bg-surface-2 px-1.5 text-[11px] text-ink-2 ring-1 ring-line">{count}</span>}
    </T.Trigger>
  )
}
export const TabsContent = T.Content
