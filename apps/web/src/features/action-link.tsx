import { useQuery } from '@tanstack/react-query'
import { Link, useParams } from '@tanstack/react-router'
import { Check, MailOpen } from 'lucide-react'
import { useState } from 'react'
import { api } from '@/api'
import { problemText } from '@/api/hooks'
import { Button } from '@/components/ui/button'
import { Amount, EmptyState, RowsSkeleton } from '@/components/ui/data'
import { ConsequenceLine, RecommendationLine, RejectSheet, useApprove } from './decision'

/** Landing page for an email deep link. Opening it never changes state: the person confirms here, behind SSO. */
export default function ActionLink() {
  const { token } = useParams({ from: '/app/approve/$token' })
  const { data: card, isLoading, error } = useQuery({ queryKey: ['action-link', token], queryFn: () => api.actionLink(token), retry: false })
  const approve = useApprove()
  const [reject, setReject] = useState(false)
  const [done, setDone] = useState(false)
  if (isLoading) return <div className="p-8"><RowsSkeleton rows={3} /></div>
  if (error || !card) return <EmptyState title="This link is no longer valid" body={error ? problemText(error) : 'It may have been used already, or the request changed. Open your approvals instead.'} action={<Button asChild><Link to="/inbox">Open approvals</Link></Button>} />
  const r = card.request
  return (
    <div className="mx-auto max-w-xl px-5 py-10">
      <span className="eyebrow"><MailOpen size={13} className="me-1" />Opened from email</span>
      <h1 className="mt-3">Confirm your decision</h1>
      <p className="mt-2 text-[14px] text-muted">Nothing has been approved yet. Opening an email link never acts on its own.</p>
      <div className="mt-6 space-y-4 rounded-md border border-line-strong bg-surface p-5">
        <p className="text-[15px]">{card.sentence}</p>
        <Amount money={r.amount} usd={r.total_usd_minor} showUsd size="xl" className="items-start" />
        <RecommendationLine card={card} />
        <ConsequenceLine text={card.consequence} />
        {done ? (
          <p className="flex items-center gap-2 text-[14px] text-ok" role="status"><Check size={16} /> Approved. You can undo this for 5 seconds from the notice below.</p>
        ) : (
          <div className="flex gap-2 pt-1">
            <Button size="lg" onClick={() => { approve(card, { hold: card.requires_hold }); setDone(true) }}>Approve</Button>
            <Button size="lg" variant="secondary" onClick={() => setReject(true)}>Reject</Button>
            <Button asChild size="lg" variant="ghost"><Link to="/requests/$id" params={{ id: r.id }}>Open request</Link></Button>
          </div>
        )}
      </div>
      <RejectSheet card={card} open={reject} onOpenChange={setReject} onDone={() => setDone(true)} />
    </div>
  )
}
