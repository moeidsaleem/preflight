import { useQueryClient } from '@tanstack/react-query'
import { Link, Outlet, useNavigate, useRouterState } from '@tanstack/react-router'
import { BarChart3, CircleDollarSign, CircleUserRound, FolderKanban, History, Inbox, Home, Languages, LayoutGrid, ListChecks, Menu, Moon, Plus, Search, Settings2, Shield, Sun, UserRoundCog, WifiOff, LogOut } from 'lucide-react'
import * as Popover from '@radix-ui/react-popover'
import { useEffect, useRef, useState, useSyncExternalStore, type ReactNode } from 'react'
import { useIsMobile } from '@/lib/media'
import { api } from '@/api'
import { useMe } from '@/api/hooks'
import { CommandPalette } from '@/components/command'
import { NotificationBell } from '@/components/notifications'
import { DemoChip } from '@/components/demo-chip'
import { Avatar } from '@/components/ui/data'
import { Wordmark } from '@/components/ui/logo'
import { Sheet } from '@/components/ui/overlay'
import { toast } from '@/components/ui/toast'
import { MotionConfig } from 'motion/react'
import { Toaster } from '@/components/ui/toast'
import { TooltipProvider } from '@/components/ui/overlay'
import { cn } from '@/lib/cn'
import { useI18n } from '@/lib/i18n'
import { flushQueue, readQueue, subscribeQueue } from '@/lib/offline'
import { startLive } from '@/lib/live'
import { useShortcuts } from '@/lib/shortcuts'
import { useTheme } from '@/lib/theme'
import type { Role } from '@/api/types'

interface NavItem { to: string; label: string; icon: ReactNode; roles?: Role[]; id?: string }
const ALL_APPROVERS: Role[] = ['manager', 'dept_head', 'it_approver', 'coo', 'finance', 'admin']

function useNav(): { main: NavItem[]; more: NavItem[] } {
  const { t } = useI18n()
  const i = { size: 17, strokeWidth: 1.5 }
  return {
    main: [
      { to: '/', label: t('nav.home'), icon: <Home {...i} />, id: 'home' },
      { to: '/inbox', label: t('nav.inbox'), icon: <Inbox {...i} />, id: 'inbox' },
      { to: '/requests', label: t('nav.requests'), icon: <ListChecks {...i} /> },
      { to: '/dashboard', label: t('nav.dashboard'), icon: <BarChart3 {...i} />, id: 'dashboard' },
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
  const mobile = useIsMobile()
  const [langOpen, setLangOpen] = useState(false)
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
  useEffect(() => {
    // Anything still queued (undo window not over yet when the connection came back, or a send that failed) goes out on a short tick.
    const id = window.setInterval(() => { if (navigator.onLine && readQueue().length) void flushQueue(qc).then((n) => { if (n) toast({ kind: 'ok', title: `${n} queued ${n === 1 ? 'decision' : 'decisions'} sent` }) }) }, 2000)
    return () => window.clearInterval(id)
  }, [qc])
  useEffect(() => { setMenu(false) }, [path])
  const first = useRef(true)
  useEffect(() => {
    const titles: [string, string][] = [['/requests/new', t('nav.new')], ['/requests', t('nav.requests')], ['/inbox', t('nav.inbox')], ['/dashboard', t('nav.dashboard')], ['/finance', t('nav.finance')], ['/projects', t('nav.projects')], ['/delegation', t('nav.delegation')], ['/audit', t('nav.audit')], ['/admin', t('nav.admin')], ['/action', t('nav.inbox')]]
    const hit = titles.find(([p]) => path === p || path.startsWith(p + '/'))
    document.title = `${hit ? hit[1] : path === '/' ? t('nav.home') : 'Preflight'} · Preflight`
    if (first.current) { first.current = false; return }
    document.getElementById('main')?.focus({ preventScroll: true })
  }, [path, t])
  useEffect(() => {
    let next: string | null = null
    try { next = sessionStorage.getItem('pf-next'); sessionStorage.removeItem('pf-next') } catch { /* ignore */ }
    if (next && next !== '/' && next !== path && !next.startsWith('/sign-in')) void nav({ to: next })
  }, []) // eslint-disable-line react-hooks/exhaustive-deps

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
    <Link key={n.to} to={n.to} data-testid={n.id ? `nav-${n.id}` : undefined} className={cn('relative flex h-9 items-center gap-3 rounded-sm px-3 text-[14px] text-ink-2 transition-colors hover:bg-accent-wash hover:text-ink aria-[current=page]:bg-accent-wash aria-[current=page]:font-medium aria-[current=page]:text-ink', extra)} aria-current={active(n.to) ? 'page' : undefined}>
      {n.icon}
      <span>{n.label}</span>
      {n.to === '/inbox' && pending > 0 && <span className="num ms-auto rounded-[3px] bg-accent px-1.5 text-[11px] text-on-accent">{pending}</span>}
    </Link>
  )

  return (
    <MotionConfig reducedMotion="user"><TooltipProvider>
    <div className="min-h-dvh md:grid md:grid-cols-[15.5rem_1fr]">
      <a href="#main" className="sr-only focus:not-sr-only focus:fixed focus:start-3 focus:top-3 focus:z-[100] focus:rounded-sm focus:bg-ink focus:px-3 focus:py-2 focus:text-bg">Skip to content</a>
      {!mobile && <aside className="sticky top-0 flex h-dvh flex-col border-e border-line bg-bg" aria-label="Primary">
        <div className="flex h-14 items-center border-b border-line px-5"><Link to="/" aria-label="Preflight home"><Wordmark /></Link></div>
        <Link to="/requests/new" data-testid="nav-new" className="mx-3 mt-4 inline-flex h-9 items-center justify-center gap-2 rounded-sm bg-accent px-3 text-[14px] font-medium text-on-accent hover:bg-accent-hover">
          <Plus size={16} strokeWidth={1.75} /> {t('nav.new')} <kbd className="num ms-auto rounded-[2px] bg-on-accent/15 px-1 text-[11px]">N</kbd>
        </Link>
        <nav className="mt-4 flex flex-1 flex-col gap-0.5 px-3" aria-label="Main">
          {main.map((n) => link(n))}
          <div className="my-3 border-t border-line" />
          {more.map((n) => link(n))}
        </nav>
        <div className="border-t border-line p-3">
          <div className="flex items-center gap-2.5 px-1 py-1.5" data-testid="user-menu">
            <Avatar name={me?.user.display_name ?? '?'} size={30} />
            <div className="min-w-0 flex-1 leading-tight">
              <p className="truncate text-[13px] font-medium">{me?.user.display_name}</p>
              <p className="truncate text-[12px] text-muted">{me?.user.title}</p>
            </div>
          </div>
        </div>
      </aside>}

      <div className="flex min-w-0 flex-col">
        <header className="sticky top-0 z-30 flex h-14 items-center gap-2 border-b border-line bg-bg px-4 md:px-8">
          <Link to="/" className="md:hidden" aria-label="Preflight home"><Wordmark /></Link>
          <button onClick={() => window.dispatchEvent(new Event('pf:palette'))} className="ms-auto hidden h-9 w-72 items-center gap-2 rounded-sm border border-line-strong bg-surface px-3 text-[13px] text-muted hover:border-accent md:ms-0 md:flex">
            <Search size={14} strokeWidth={1.5} /> Search or run a command <kbd className="num ms-auto rounded-[2px] border border-line px-1 text-[11px]">⌘K</kbd>
          </button>
          <div className="ms-auto flex items-center gap-1">
            <button className="grid size-10 place-items-center rounded-sm text-ink-2 hover:bg-accent-wash md:hidden" aria-label="Search" onClick={() => window.dispatchEvent(new Event('pf:palette'))}><Search size={18} strokeWidth={1.5} /></button>
            <NotificationBell />
            <Popover.Root open={langOpen} onOpenChange={setLangOpen}>
              <Popover.Trigger className="grid size-10 place-items-center rounded-sm text-ink-2 hover:bg-accent-wash md:size-9" aria-label="Language" data-testid="lang-toggle"><Languages size={17} strokeWidth={1.5} /></Popover.Trigger>
              <Popover.Portal><Popover.Content align="end" sideOffset={6} className="z-50 w-40 rounded-md border border-line-strong bg-surface p-1" role="listbox" aria-label="Language">
                {([['en', 'English'], ['ar', 'العربية']] as const).map(([v, l]) => (
                  <button key={v} role="option" aria-selected={lang === v} lang={v} onClick={() => { setLang(v); setLangOpen(false) }} className="flex min-h-10 w-full items-center justify-between rounded-sm px-3 text-start text-[14px] hover:bg-accent-wash aria-selected:font-medium">{l}{lang === v && <span aria-hidden>✓</span>}</button>
                ))}
              </Popover.Content></Popover.Portal>
            </Popover.Root>
            <button className="grid size-10 place-items-center rounded-sm text-ink-2 hover:bg-accent-wash md:size-9" aria-label={theme === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'} data-testid="theme-toggle" onClick={toggle}>{theme === 'dark' ? <Sun size={17} strokeWidth={1.5} /> : <Moon size={17} strokeWidth={1.5} />}</button>
            {mobile && <button className="ms-0.5 grid size-10 place-items-center rounded-sm hover:bg-accent-wash" aria-label={`Account menu, ${me?.user.display_name ?? ''}`} data-testid="user-menu" onClick={() => setMenu(true)}><CircleUserRound size={22} strokeWidth={1.5} /></button>}
            <button className="ms-1 hidden h-9 items-center gap-2 rounded-sm px-2 text-[13px] text-ink-2 hover:bg-accent-wash md:flex" data-testid={mobile ? undefined : 'signout'} onClick={() => api.signOut()}><LogOut size={15} strokeWidth={1.5} />{t('nav.signout')}</button>
          </div>
        </header>
        {!online && (
          <div role="status" className="flex items-center gap-2 border-b border-line bg-warn-wash px-4 py-2 text-[13px] text-warn md:px-8" data-testid="offline-banner">
            <WifiOff size={15} strokeWidth={1.5} /> Offline. {queued > 0 ? <><span className="num rounded-[3px] bg-warn px-1.5 text-[12px] text-bg" data-testid="queued-count">{queued}</span> decision{queued === 1 ? '' : 's'} queued, sent when you are back online.</> : 'Decisions you make are queued and sent when you are back online.'}
          </div>
        )}
        {(me?.delegations_in?.length ?? 0) > 0 && (
          <div className="flex flex-wrap items-center gap-2 border-b border-line bg-accent-wash px-4 py-2 text-[13px] text-accent md:px-8" role="status" data-testid="covering-banner">
            You are covering for {me!.delegations_in.map((d) => d.delegator.display_name).join(', ')}. Your decisions on their steps show as "on behalf of" in the audit trail.
          </div>
        )}
        <main id="main" className="flex min-w-0 flex-1 flex-col pb-24 outline-none md:pb-0" tabIndex={-1}>
          <Outlet />
          <div className="mt-auto"><DemoChip className="border-t border-line px-5 py-3 md:px-8" /></div>
        </main>
      </div>

      {mobile && <nav className="safe-b fixed inset-x-0 bottom-0 z-40 border-t border-line bg-bg pt-1.5" aria-label="Mobile">
        <ul className="mx-auto flex max-w-md items-stretch justify-around px-2">
          {[main[0], main[1]].map((n) => n && (
            <li key={n.to} className="flex-1"><Link to={n.to} data-testid={n.id ? `nav-${n.id}` : undefined} aria-current={active(n.to) ? 'page' : undefined} className="relative flex min-h-12 flex-col items-center justify-center gap-0.5 rounded-sm text-[11px] text-muted aria-[current=page]:text-accent">
              {n.icon}<span>{n.label}</span>
              {n.to === '/inbox' && pending > 0 && <span className="num absolute end-[22%] top-0.5 rounded-[3px] bg-accent px-1 text-[10px] text-on-accent">{pending}</span>}
            </Link></li>
          ))}
          <li className="flex-1"><Link to="/requests/new" data-testid="nav-new" className="mx-auto -mt-4 grid size-12 place-items-center rounded-sm bg-accent text-on-accent" aria-label={t('nav.new')}><Plus size={22} strokeWidth={1.75} /></Link></li>
          {[main[2], main[3]].map((n) => n && (
            <li key={n.to} className="flex-1"><Link to={n.to} data-testid={n.id ? `nav-${n.id}` : undefined} aria-current={active(n.to) ? 'page' : undefined} className="flex min-h-12 flex-col items-center justify-center gap-0.5 rounded-sm text-[11px] text-muted aria-[current=page]:text-accent">{n.icon}<span>{n.label}</span></Link></li>
          ))}
          <li className="flex-1"><button onClick={() => setMenu(true)} className="flex min-h-12 w-full flex-col items-center justify-center gap-0.5 rounded-sm text-[11px] text-muted" aria-label="More"><Menu size={17} strokeWidth={1.5} /><span>More</span></button></li>
        </ul>
      </nav>}
      <Sheet open={menu} onOpenChange={setMenu} title="Menu" side="bottom">
        <div className="flex flex-col gap-0.5">
          {[...main.slice(4), ...more].map((n) => link(n, 'h-11'))}
          <button className="flex h-11 items-center gap-3 rounded-sm px-3 text-[14px] text-ink-2 hover:bg-accent-wash" data-testid={mobile ? 'signout' : undefined} onClick={() => api.signOut()}><LogOut size={17} strokeWidth={1.5} />{t('nav.signout')}</button>
          <div className="mt-2 flex items-center gap-3 border-t border-line px-3 pt-3 text-[13px] text-muted"><LayoutGrid size={14} />Signed in as {me?.user.display_name}</div>
        </div>
      </Sheet>
      <CommandPalette helpOpen={help} setHelpOpen={setHelp} />
    </div>
    <Toaster />
    </TooltipProvider></MotionConfig>
  )
}
