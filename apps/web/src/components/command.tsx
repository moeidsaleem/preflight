import { Command } from 'cmdk'
import * as D from '@radix-ui/react-dialog'
import { useNavigate } from '@tanstack/react-router'
import { useEffect, useState } from 'react'
import { api, MOCK } from '@/api'
import { useRequests } from '@/api/hooks'
import { useTheme } from '@/lib/theme'
import { useI18n } from '@/lib/i18n'
import { SHORTCUT_HELP } from '@/lib/shortcuts'
import { Dialog } from '@/components/ui/overlay'

export function CommandPalette({ helpOpen, setHelpOpen }: { helpOpen: boolean; setHelpOpen: (o: boolean) => void }) {
  const [open, setOpen] = useState(false)
  const nav = useNavigate()
  const { toggle } = useTheme()
  const { lang, setLang, t } = useI18n()
  const { data } = useRequests({ limit: 30 })
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); setOpen((o) => !o) }
    }
    const onOpen = () => setOpen(true)
    window.addEventListener('keydown', onKey)
    window.addEventListener('pf:palette', onOpen)
    return () => { window.removeEventListener('keydown', onKey); window.removeEventListener('pf:palette', onOpen) }
  }, [])
  const go = (to: string) => { setOpen(false); void nav({ to }) }
  const item = 'flex min-h-10 cursor-pointer items-center gap-3 rounded-sm px-3 text-[14px] text-ink aria-selected:bg-accent-wash'
  return (
    <>
      <D.Root open={open} onOpenChange={setOpen}>
        <D.Portal>
          <D.Overlay className="fixed inset-0 z-[60] bg-[color-mix(in_srgb,var(--text-1)_45%,transparent)]" />
          <D.Content aria-label="Command palette" className="fixed start-1/2 top-[12vh] z-[61] w-[min(94vw,36rem)] -translate-x-1/2 rounded-lg border border-line-strong bg-surface shadow-[var(--shadow-float)] rtl:translate-x-1/2">
            <D.Title className="sr-only">Command palette</D.Title>
            <D.Description className="sr-only">Search requests and run commands</D.Description>
            <Command label="Command palette" loop>
              <Command.Input autoFocus placeholder="Search requests, go to, or run a command" className="h-12 w-full border-b border-line bg-transparent px-4 text-[15px] outline-none placeholder:text-muted" />
              <Command.List className="scroll-y max-h-[50vh] p-2">
                <Command.Empty className="px-3 py-6 text-center text-[13px] text-muted">No match</Command.Empty>
                <Command.Group heading="Go to" className="[&_[cmdk-group-heading]]:px-3 [&_[cmdk-group-heading]]:py-1.5 [&_[cmdk-group-heading]]:text-[11px] [&_[cmdk-group-heading]]:uppercase [&_[cmdk-group-heading]]:tracking-wider [&_[cmdk-group-heading]]:text-muted">
                  {[['/', t('nav.home'), 'G H'], ['/inbox', t('nav.inbox'), 'G I'], ['/requests', t('nav.requests'), 'G R'], ['/dashboard', t('nav.dashboard'), 'G D'], ['/finance', t('nav.finance'), 'G F'], ['/projects', t('nav.projects'), ''], ['/delegation', t('nav.delegation'), ''], ['/audit', t('nav.audit'), ''], ['/admin', t('nav.admin'), ''], ['/demo', t('nav.demo'), '']].map(([to, label, k]) => (
                    <Command.Item key={to} value={`go ${label}`} onSelect={() => go(to!)} className={item}>{label}<kbd className="num ms-auto text-[11px] text-muted">{k}</kbd></Command.Item>
                  ))}
                </Command.Group>
                <Command.Group heading="Actions" className="[&_[cmdk-group-heading]]:px-3 [&_[cmdk-group-heading]]:py-1.5 [&_[cmdk-group-heading]]:text-[11px] [&_[cmdk-group-heading]]:uppercase [&_[cmdk-group-heading]]:tracking-wider [&_[cmdk-group-heading]]:text-muted">
                  <Command.Item value="new request" onSelect={() => go('/requests/new')} className={item}>{t('nav.new')}<kbd className="num ms-auto text-[11px] text-muted">N</kbd></Command.Item>
                  <Command.Item value="toggle theme dark light" onSelect={() => { toggle(); setOpen(false) }} className={item}>Toggle theme</Command.Item>
                  <Command.Item value="language arabic english" onSelect={() => { setLang(lang === 'en' ? 'ar' : 'en'); setOpen(false) }} className={item}>{t('lang.toggle')}</Command.Item>
                  <Command.Item value="keyboard shortcuts help" onSelect={() => { setOpen(false); setHelpOpen(true) }} className={item}>Keyboard shortcuts<kbd className="num ms-auto text-[11px] text-muted">?</kbd></Command.Item>
                  <Command.Item value="sign out" onSelect={() => api.signOut()} className={item}>{t('nav.signout')}</Command.Item>
                  {MOCK && <Command.Item value="demo switch user" onSelect={() => go('/demo')} className={item}>Switch demo user</Command.Item>}
                </Command.Group>
                {data && data.items.length > 0 && (
                  <Command.Group heading="Requests" className="[&_[cmdk-group-heading]]:px-3 [&_[cmdk-group-heading]]:py-1.5 [&_[cmdk-group-heading]]:text-[11px] [&_[cmdk-group-heading]]:uppercase [&_[cmdk-group-heading]]:tracking-wider [&_[cmdk-group-heading]]:text-muted">
                    {data.items.map((r) => (
                      <Command.Item key={r.id} value={`${r.number} ${r.title} ${r.requester.display_name}`} onSelect={() => { setOpen(false); void nav({ to: '/requests/$id', params: { id: r.id } }) }} className={item}>
                        <span className="num text-[12px] text-muted">{r.number}</span><span className="truncate">{r.title}</span>
                      </Command.Item>
                    ))}
                  </Command.Group>
                )}
              </Command.List>
            </Command>
          </D.Content>
        </D.Portal>
      </D.Root>
      <Dialog open={helpOpen} onOpenChange={setHelpOpen} title="Keyboard shortcuts" description="Everything is reachable without a mouse.">
        <dl className="divide-y divide-line text-[14px]">
          {SHORTCUT_HELP.map(([k, d]) => (
            <div key={k} className="flex items-center justify-between py-2"><dt>{d}</dt><dd><kbd className="num rounded-[3px] border border-line-strong bg-surface-2 px-1.5 py-0.5 text-[12px]">{k}</kbd></dd></div>
          ))}
        </dl>
      </Dialog>
    </>
  )
}
