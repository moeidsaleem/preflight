import * as Popover from '@radix-ui/react-popover'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { Bell, Mail, MessageSquare, MonitorSmartphone } from 'lucide-react'
import { api } from '@/api'
import { useMe } from '@/api/hooks'
import { cn } from '@/lib/cn'
import { newKey } from '@/lib/idempotency'
import { ago } from '@/lib/time'

const icon = { email: Mail, teams: MessageSquare, inapp: MonitorSmartphone } as const

/** Notification centre. Opening an item marks it read: the read receipt approvers cannot dodge. */
export function NotificationBell() {
  const { data: me } = useMe()
  const qc = useQueryClient()
  const nav = useNavigate()
  const { data } = useQuery({ queryKey: ['notifications'], queryFn: () => api.notifications(), staleTime: 20_000 })
  const unread = me?.unread_notifications ?? 0
  const open = async (n: NonNullable<typeof data>[number]) => {
    if (n.status !== 'read' && !n.read_at) {
      await api.markRead(n.id, { key: newKey() }).catch(() => undefined)
      void qc.invalidateQueries({ queryKey: ['notifications'] })
      void qc.invalidateQueries({ queryKey: ['me'] })
    }
    if (n.request_id) void nav({ to: '/requests/$id', params: { id: n.request_id } })
  }
  return (
    <Popover.Root>
      <Popover.Trigger className="relative grid size-10 place-items-center rounded-sm text-ink-2 hover:bg-accent-wash md:size-9" aria-label={`Notifications${unread ? `, ${unread} unread` : ''}`} data-testid="notifications">
        <Bell size={17} strokeWidth={1.5} />
        {unread > 0 && <span className="num absolute -end-0.5 -top-0.5 min-w-4 rounded-[3px] bg-accent px-1 text-center text-[10px] leading-4 text-on-accent">{unread > 99 ? '99+' : unread}</span>}
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Content align="end" sideOffset={6} className="z-50 w-[min(94vw,24rem)] rounded-md border border-line-strong bg-surface shadow-[var(--shadow-float)]">
          <div className="flex items-center justify-between border-b border-line px-4 py-2.5"><h3 className="text-[14px]">Notifications</h3><span className="text-[12px] text-muted">{unread} unread</span></div>
          <ul className="scroll-y max-h-[60vh] divide-y divide-line">
            {(data ?? []).length === 0 && <li className="px-4 py-6 text-center text-[13px] text-muted">Nothing yet.</li>}
            {(data ?? []).slice(0, 30).map((n) => {
              const Icon = icon[n.channel] ?? Bell
              const read = n.status === 'read' || !!n.read_at
              return (
                <li key={n.id}>
                  <button onClick={() => void open(n)} className={cn('flex w-full items-start gap-3 px-4 py-3 text-start hover:bg-accent-wash', !read && 'bg-accent-wash/50')}>
                    <Icon size={15} strokeWidth={1.5} className="mt-0.5 shrink-0 text-muted" />
                    <span className="min-w-0 flex-1"><span className={cn('block text-[13.5px]', !read && 'font-medium')}>{n.subject}</span><span className="block text-[12px] text-muted">{n.channel} · {ago(n.created_at)}{read ? ' · read' : ''}</span></span>
                  </button>
                </li>
              )
            })}
          </ul>
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  )
}
