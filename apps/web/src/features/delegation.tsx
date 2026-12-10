import { useQuery } from '@tanstack/react-query'
import { UserRoundCog } from 'lucide-react'
import { useState } from 'react'
import { api } from '@/api'
import { problemText, useAction, useMe, useUsers } from '@/api/hooks'
import { Button } from '@/components/ui/button'
import { Avatar, Badge, EmptyState, PageHeader, RowsSkeleton } from '@/components/ui/data'
import { Combobox, Field, Input } from '@/components/ui/form'
import { toast } from '@/components/ui/toast'
import { formatUsd } from '@/lib/money'
import { formatDate } from '@/lib/time'

const stateTone = { active: 'ok', scheduled: 'accent', ended: 'neutral', revoked: 'neutral' } as const

export default function Delegation() {
  const { data: me } = useMe()
  const users = useUsers()
  const list = useQuery({ queryKey: ['delegations'], queryFn: () => api.delegations() })
  const [to, setTo] = useState('')
  const today = new Date().toISOString().slice(0, 10)
  const [start, setStart] = useState(today)
  const [end, setEnd] = useState(new Date(Date.now() + 7 * 864e5).toISOString().slice(0, 10))
  const [reason, setReason] = useState('')
  const create = useAction(async (_: void, key) => api.createDelegation({ delegate_id: to, starts_at: new Date(start + 'T00:00:00+04:00').toISOString(), ends_at: new Date(end + 'T23:59:59+04:00').toISOString(), reason: reason || undefined }, { key }), {
    onSuccess: () => { toast({ kind: 'ok', title: 'Delegation set', body: 'Decisions show "on behalf of" in the audit trail.' }); void list.refetch(); setTo('') },
    onError: (e) => toast({ kind: 'error', title: 'Not allowed', body: problemText(e) }),
  })
  const revoke = useAction(async (id: string, key) => api.revokeDelegation(id, { key }), { onSuccess: () => { toast({ title: 'Delegation revoked' }); void list.refetch() } })
  return (
    <div>
      <PageHeader eyebrow="Cover while away" title="Delegation" sub="Pick one person for the dates you are away. Every decision shows who acted on whose behalf." />
      <div className="grid lg:grid-cols-[22rem_1fr] lg:divide-x lg:divide-line rtl:lg:divide-x-reverse">
        <section className="space-y-4 px-5 py-6 md:px-8" aria-label="New delegation">
          <h2 className="text-[16px]">New delegation</h2>
          <p className="text-[13px] text-muted">From {me?.user.display_name}</p>
          <Field label="Deputy" htmlFor="dl-to"><Combobox id="dl-to" value={to} onValueChange={setTo} placeholder="Choose a person" searchPlaceholder="Search people" options={(users.data ?? []).filter((u) => u.id !== me?.user.id && u.active !== false).map((u) => ({ value: u.id, label: u.display_name, hint: u.title }))} /></Field>
          <div className="grid grid-cols-2 gap-3"><Field label="From" htmlFor="dl-s"><Input id="dl-s" type="date" value={start} onChange={(e) => setStart(e.target.value)} /></Field><Field label="Until" htmlFor="dl-e"><Input id="dl-e" type="date" min={start} value={end} onChange={(e) => setEnd(e.target.value)} /></Field></div>
          <Field label="Reason (optional)" htmlFor="dl-r"><Input id="dl-r" value={reason} onChange={(e) => setReason(e.target.value)} placeholder="For example: travelling" /></Field>
          <Button disabled={!to || end < start} loading={create.isPending} onClick={() => create.run()}><UserRoundCog size={16} />Set delegation</Button>
          <div className="border-t border-line pt-4 text-[13px] text-muted" data-testid="never-delegated">
            <p className="font-medium text-ink">Never delegated</p>
            <ul className="mt-1 list-disc space-y-1 ps-4">
              <li>Requests the person covering raised, that pay them, or that come from their own reporting line.</li>
              <li>Commitments above USD {formatUsd(me?.policy.delegate_cap_usd_minor ?? 2500000)}. These wait for you; the COO's can also go to the Head of Finance.</li>
              <li>Changing the policy, the thresholds or this delegation.</li>
            </ul>
          </div>
        </section>
        <section aria-label="Delegations">
          <h2 className="px-5 py-4 text-[16px] md:px-8">Current and past</h2>
          {list.isLoading ? <RowsSkeleton rows={3} /> : (list.data?.length ?? 0) === 0 ? <EmptyState title="No delegations" body="When you are away, name someone to cover for you." /> : (
            <ul className="border-t border-line">
              {list.data!.map((d) => (
                <li key={d.id} className="flex flex-wrap items-center gap-3 border-b border-line px-5 py-4 md:px-8">
                  <Avatar name={d.delegate.display_name} />
                  <div className="min-w-0 flex-1"><p className="text-[14px]"><span className="font-medium">{d.delegate.display_name}</span> covers <span className="font-medium">{d.delegator.display_name}</span></p><p className="num text-[12.5px] text-muted">{formatDate(d.starts_at)} to {formatDate(d.ends_at)}{d.reason ? `, ${d.reason}` : ''}</p></div>
                  <Badge tone={stateTone[d.state ?? 'ended']}>{d.state}</Badge>
                  {(d.state === 'active' || d.state === 'scheduled') && <Button size="sm" variant="ghost" onClick={() => revoke.run(d.id)}>Revoke</Button>}
                </li>
              ))}
            </ul>
          )}
        </section>
      </div>
    </div>
  )
}
