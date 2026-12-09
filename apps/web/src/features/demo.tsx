import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { ArrowRight } from 'lucide-react'
import { api } from '@/api'
import { DemoChip } from '@/components/demo-chip'
import { Avatar, Badge, RowsSkeleton } from '@/components/ui/data'
import { Wordmark } from '@/components/ui/logo'
import { Button } from '@/components/ui/button'

const roleLabel: Record<string, string> = { requester: 'Requester', manager: 'Manager', dept_head: 'Department head', it_approver: 'IT approver', coo: 'COO', finance: 'Finance', admin: 'Admin', auditor: 'Auditor' }

export default function Demo() {
  const { data, isLoading } = useQuery({ queryKey: ['demo-people'], queryFn: () => api.demoPeople() })
  return (
    <div className="min-h-dvh bg-bg">
      <header className="flex items-center justify-between border-b border-line px-5 py-4 md:px-12"><Link to="/sign-in" aria-label="Preflight"><Wordmark /></Link><Button asChild variant="ghost" size="sm"><Link to="/sign-in">Back to sign-in</Link></Button></header>
      <main className="mx-auto max-w-6xl px-5 py-8 md:px-12">
        <DemoChip className="mb-6" />
        <span className="eyebrow">For reviewers</span>
        <h1 className="mt-3">Demo switcher</h1>
        <p className="mt-2 max-w-2xl text-[14px] text-muted">Every seeded person and role at Orvane Group, with one-click sign-in through the identity provider. The password for every demo account is <span className="num rounded-[3px] bg-surface-2 px-1.5 ring-1 ring-line">preflight</span>.</p>
        <div className="mt-8 grid border-t border-s border-line sm:grid-cols-2 lg:grid-cols-3">
          {isLoading && <div className="col-span-full border-e border-b border-line"><RowsSkeleton rows={6} /></div>}
          {data?.map((p) => (
            <button key={p.id} onClick={() => api.signIn(p.email)} className="group flex flex-col gap-3 border-b border-e border-line bg-surface p-5 text-start transition-colors hover:bg-accent-wash focus-visible:bg-accent-wash">
              <div className="flex items-start gap-3">
                <Avatar name={p.display_name} size={36} />
                <div className="min-w-0 flex-1"><p className="truncate text-[15px] font-medium"><span className="sr-only">Sign in as </span>{p.display_name}</p><p className="truncate text-[13px] text-muted">{p.title}</p></div>
                <ArrowRight size={16} strokeWidth={1.5} className="flip-rtl mt-1 text-muted transition-transform group-hover:translate-x-0.5" />
              </div>
              <div className="flex flex-wrap gap-1.5">{p.roles.filter((r) => r !== 'requester' || p.roles.length === 1).map((r) => <Badge key={r} tone={r === 'coo' || r === 'finance' || r === 'admin' ? 'accent' : 'neutral'}>{roleLabel[r] ?? r}</Badge>)}</div>
              {p.story && <p className="text-[13px] text-ink-2">{p.story}</p>}
            </button>
          ))}
        </div>
      </main>
    </div>
  )
}
