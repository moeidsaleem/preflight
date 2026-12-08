import { useQueryClient } from '@tanstack/react-query'
import { Link, Outlet, useNavigate, useRouterState } from '@tanstack/react-router'
import { BarChart3, CircleDollarSign, FolderKanban, History, Inbox, Home, Languages, LayoutGrid, ListChecks, Menu, Moon, Plus, Search, Settings2, Shield, Sun, UserRoundCog, WifiOff, LogOut } from 'lucide-react'
import { useEffect, useState, useSyncExternalStore, type ReactNode } from 'react'
import { api } from '@/api'
import { useMe } from '@/api/hooks'
import { CommandPalette } from '@/components/command'
import { Avatar } from '@/components/ui/data'
import { Wordmark } from '@/components/ui/logo'
import { Sheet } from '@/components/ui/overlay'
import { toast } from '@/components/ui/toast'
import { cn } from '@/lib/cn'
import { useI18n } from '@/lib/i18n'
import { flushQueue, readQueue, subscribeQueue } from '@/lib/offline'
import { startLive } from '@/lib/live'
import { useShortcuts } from '@/lib/shortcuts'
import { useTheme } from '@/lib/theme'
import type { Role } from '@/api/types'

interface NavItem { to: string; label: string; icon: ReactNode; roles?: Role[] }
const ALL_APPROVERS: Role[] = ['manager', 'dept_head', 'it_approver', 'coo', 'finance', 'admin']

function useNav(): { main: NavItem[]; more: NavItem[] } {
  const { t } = useI18n()
  const i = { size: 17, strokeWidth: 1.5 }
  return {
    main: [
      { to: '/', label: t('nav.home'), icon: <Home {...i} /> },
      { to: '/inbox', label: t('nav.inbox'), icon: <Inbox {...i} /> },
      { to: '/requests', label: t('nav.requests'), icon: <ListChecks {...i} /> },
      { to: '/dashboard', label: t('nav.dashboard'), icon: <BarChart3 {...i} /> },
      { to: '/finance', label: t('nav.finance'), icon: <CircleDollarSign {...i} />, roles: ['finance', 'admin', 'coo'] },
      { to: '/projects', label: t('nav.projects'), icon: <FolderKanban {...i} /> },
    ],
    more: [
      { to: '/delegation', label: t('nav.delegation'), icon: <UserRoundCog {...i} />, roles: ALL_APPROVERS },
      { to: '/audit', label: t('nav.audit'), icon: <History {...i} />, roles: ['auditor', 'admin', 'finance', 'coo'] },
      { to: '/admin', label: t('nav.admin'), icon: <Settings2 {...i} />, roles: ['admin'] },
      { to: '/demo', label: t('nav.demo'), icon: <Shield {...i} /> },
    ],
  }
}

function useQueueCount() {
  return useSyncExternalStore(subscribeQueue, () => readQueue().length, () => 0)
}

export function AppShell() {
  const { data: me } = useMe()
  const qc = useQueryClient()
  const nav = useNavigate()
  const { theme, toggle } = useTheme()
  const { lang, setLang, t } = useI18n()
  const path = useRouterState({ select: (s) => s.location.pathname })
  const [menu, setMenu] = useState(false)
  const [help, setHelp] = useState(false)
  const items = useNav()
  const queued = useQueueCount()
  const [online, setOnline] = useState(() => navigator.onLine)

  useEffect(() => startLive(qc), [qc])
  useEffect(() => {
    const up = () => { setOnline(true); void flushQueue(qc).then((n) => { if (n) toast({ kind: 'ok', title: `${n} queued ${n === 1 ? 'decision' : 'decisions'} sent` }) }) }
    const down = () => setOnline(false)
    window.addEventListener('online', up)
    window.addEventListener('offline', down)
    if (navigator.onLine && readQueue().length) up()
    return () => { window.removeEventListener('online', up); window.removeEventListener('offline', down) }
  }, [qc])
  useEffect(() => { setMenu(false) }, [path])

  useShortcuts({
    n: () => void nav({ to: '/requests/new' }),
    '?': () => setHelp(true),
    'g h': () => void nav({ to: '/' }),
    'g i': () => void nav({ to: '/inbox' }),
    'g r': () => void nav({ to: '/requests' }),
    'g d': () => void nav({ to: '/dashboard' }),
    'g f': () => void nav({ to: '/finance' }),
  })

  const roles = me?.roles ?? []
  const visible = (n: NavItem) => !n.roles || n.roles.some((r) => roles.includes(r))
  const main = items.main.filter(visible)
  const more = items.more.filter(visible)
  const active = (to: string) => (to === '/' ? path === '/' : path === to || path.startsWith(to + '/'))
  const pending = me?.pending_count ?? 0

  const link = (n: NavItem, extra?: string) => (
    <Link key={n.to} to={n.to} className={cn('relative flex h-9 items-center gap-3 rounded-sm px-3 text-[14px] text-ink-2 transition-colors hover:bg-accent-wash hover:text-ink aria-[current=page]:bg-accent-wash aria-[current=page]:font-medium aria-[current=page]:text-ink', extra)} aria-current={active(n.to) ? 'page' : undefined}>
      {n.icon}
      <span>{n.label}</span>
      {n.to === '/inbox' && pending > 0 && <span className="num ms-auto rounded-[3px] bg-accent px-1.5 text-[11px] text-on-accent">{pending}</span>}
    </Link>
  )

  return (
    <div className="min-h-dvh md:grid md:grid-cols-[15.5rem_1fr]">
      <a href="#main" className="sr-only focus:not-sr-only focus:fixed focus:start-3 focus:top-3 focus:z-[100] focus:rounded-sm focus:bg-ink focus:px-3 focus:py-2 focus:text-bg">Skip to content</a>
      <aside className="sticky top-0 hidden h-dvh flex-col border-e border-line bg-bg md:flex" aria-label="Primary">
        <div className="flex h-14 items-center border-b border-line px-5"><Link to="/" aria-label="Preflight home"><Wordmark /></Link></div>
        <Link to="/requests/new" className="mx-3 mt-4 inline-flex h-9 items-center justify-center gap-2 rounded-sm bg-accent px-3 text-[14px] font-medium text-on-accent hover:bg-accent-hover">
          <Plus size={16} strokeWidth={1.75} /> {t('nav.new')} <kbd className="num ms-auto rounded-[2px] bg-on-accent/15 px-1 text-[11px]">N</kbd>
        </Link>
        <nav className="mt-4 flex flex-1 flex-col gap-0.5 px-3" aria-label="Main">
          {main.map((n) => link(n))}
          <div className="my-3 border-t border-line" />
          {more.map((n) => link(n))}
        </nav>
        <div className="border-t border-line p-3">
          <div className="flex items-center gap-2.5 px-1 py-1.5">
            <Avatar name={me?.user.display_name ?? '?'} size={30} />
            <div className="min-w-0 flex-1 leading-tight">
              <p className="truncate text-[13px] font-medium">{me?.user.display_name}</p>
              <p className="truncate text-[12px] text-muted">{me?.user.title}</p>
            </div>
          </div>
        </div>
      </aside>

      <div className="flex min-w-0 flex-col">
        <header className="sticky top-0 z-30 flex h-14 items-center gap-2 border-b border-line bg-bg/95 px-4 backdrop-blur md:px-8">
          <Link to="/" className="md:hidden" aria-label="Preflight home"><Wordmark /></Link>
          <button onClick={() => window.dispatchEvent(new Event('pf:palette'))} className="ms-auto hidden h-9 w-72 items-center gap-2 rounded-sm border border-line-strong bg-surface px-3 text-[13px] text-muted hover:border-accent md:ms-0 md:flex" aria-label="Open command palette">
            <Search size={14} strokeWidth={1.5} /> Search or run a command <kbd className="num ms-auto rounded-[2px] border border-line px-1 text-[11px]">⌘K</kbd>
          </button>
          <div className="ms-auto flex items-center gap-1">
            <button className="grid size-10 place-items-center rounded-sm text-ink-2 hover:bg-accent-wash md:hidden" aria-label="Search" onClick={() => window.dispatchEvent(new Event('pf:palette'))}><Search size={18} strokeWidth={1.5} /></button>
            <button className="grid size-10 place-items-center rounded-sm text-ink-2 hover:bg-accent-wash md:size-9" aria-label={lang === 'en' ? 'Switch to Arabic' : 'Switch to English'} onClick={() => setLang(lang === 'en' ? 'ar' : 'en')}><Languages size={17} strokeWidth={1.5} /></button>
            <button className="grid size-10 place-items-center rounded-sm text-ink-2 hover:bg-accent-wash md:size-9" aria-label={theme === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'} onClick={toggle}>{theme === 'dark' ? <Sun size={17} strokeWidth={1.5} /> : <Moon size={17} strokeWidth={1.5} />}</button>
            <button className="ms-1 hidden h-9 items-center gap-2 rounded-sm px-2 text-[13px] text-ink-2 hover:bg-accent-wash md:flex" onClick={() => api.signOut()}><LogOut size={15} strokeWidth={1.5} />{t('nav.signout')}</button>
          </div>
        </header>
        {(!online || queued > 0) && (
          <div role="status" className="flex items-center gap-2 border-b border-line bg-warn-wash px-4 py-2 text-[13px] text-warn md:px-8">
            <WifiOff size={15} strokeWidth={1.5} /> {online ? `${queued} decision${queued === 1 ? '' : 's'} queued, sending now` : `Offline. ${queued ? `${queued} decision${queued === 1 ? '' : 's'} queued and will send once you are back online.` : 'Decisions you make are queued and sent when you are back online.'}`}
          </div>
        )}
        <main id="main" className="min-w-0 flex-1 pb-24 md:pb-0" tabIndex={-1}>
          <Outlet />
        </main>
      </div>

      <nav className="safe-b fixed inset-x-0 bottom-0 z-40 border-t border-line bg-bg/95 pt-1.5 backdrop-blur md:hidden" aria-label="Mobile">
        <ul className="mx-auto flex max-w-md items-stretch justify-around px-2">
          {[main[0], main[1]].map((n) => n && (
            <li key={n.to} className="flex-1"><Link to={n.to} aria-current={active(n.to) ? 'page' : undefined} className="relative flex min-h-12 flex-col items-center justify-center gap-0.5 rounded-sm text-[11px] text-muted aria-[current=page]:text-accent">
              {n.icon}<span>{n.label}</span>
              {n.to === '/inbox' && pending > 0 && <span className="num absolute end-[22%] top-0.5 rounded-[3px] bg-accent px-1 text-[10px] text-on-accent">{pending}</span>}
            </Link></li>
          ))}
          <li className="flex-1"><Link to="/requests/new" className="mx-auto -mt-4 grid size-12 place-items-center rounded-sm bg-accent text-on-accent shadow-[var(--shadow-float)]" aria-label={t('nav.new')}><Plus size={22} strokeWidth={1.75} /></Link></li>
          {[main[2], main[3]].map((n) => n && (
            <li key={n.to} className="flex-1"><Link to={n.to} aria-current={active(n.to) ? 'page' : undefined} className="flex min-h-12 flex-col items-center justify-center gap-0.5 rounded-sm text-[11px] text-muted aria-[current=page]:text-accent">{n.icon}<span>{n.label}</span></Link></li>
          ))}
          <li className="flex-1"><button onClick={() => setMenu(true)} className="flex min-h-12 w-full flex-col items-center justify-center gap-0.5 rounded-sm text-[11px] text-muted" aria-label="More"><Menu size={17} strokeWidth={1.5} /><span>More</span></button></li>
        </ul>
      </nav>
      <Sheet open={menu} onOpenChange={setMenu} title="Menu" side="bottom">
        <div className="flex flex-col gap-0.5">
          {[...main.slice(4), ...more].map((n) => link(n, 'h-11'))}
          <button className="flex h-11 items-center gap-3 rounded-sm px-3 text-[14px] text-ink-2 hover:bg-accent-wash" onClick={() => api.signOut()}><LogOut size={17} strokeWidth={1.5} />{t('nav.signout')}</button>
          <div className="mt-2 flex items-center gap-3 border-t border-line px-3 pt-3 text-[13px] text-muted"><LayoutGrid size={14} />Signed in as {me?.user.display_name}</div>
        </div>
      </Sheet>
      <CommandPalette helpOpen={help} setHelpOpen={setHelp} />
    </div>
  )
}
