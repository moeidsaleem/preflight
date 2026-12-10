import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { api } from '@/api'
import { problemText, useAction, useMe } from '@/api/hooks'
import { Button } from '@/components/ui/button'
import { DataTable, RowsSkeleton } from '@/components/ui/data'
import { Field, Input } from '@/components/ui/form'
import { toast } from '@/components/ui/toast'
import { formatMonth } from '@/lib/time'

const lastMonth = () => {
  const now = new Date()
  return new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() - 1, 1)).toISOString().slice(0, 7)
}

/** Month-end rates. Finance publishes one per currency per month; everyone else reads them. */
export function FxRates() {
  const { data: me } = useMe()
  const canPublish = !!me?.user.roles.includes('finance')
  const { data, refetch } = useQuery({ queryKey: ['fx-admin'], queryFn: () => api.fxRates() })
  const [edit, setEdit] = useState<Record<string, string>>({})
  const [month, setMonth] = useState(lastMonth)
  const save = useAction(async (v: { currency: string; rate: string }, key) => api.putFxRate({ currency: v.currency, usd_per_unit: v.rate, month }, { key }), {
    onSuccess: (_, v) => { toast({ kind: 'ok', title: `${v.currency} rate published for ${formatMonth(month)}`, body: 'Requests already submitted keep the rate locked on them.' }); setEdit({}); void refetch() },
    onError: (e) => toast({ kind: 'error', title: 'Could not publish', body: problemText(e) }),
  })
  if (!data) return <RowsSkeleton rows={4} />
  return (
    <div className="max-w-2xl space-y-3" data-testid="fx-rates-panel">
      <p className="text-[13px] text-muted">USD per one unit of local currency, at month end. A request locks the latest published rate when it is submitted.{canPublish ? '' : ' Only Finance can publish.'}</p>
      {canPublish && <Field label="Month being published" htmlFor="fx-month"><Input id="fx-month" type="month" max={lastMonth()} value={month} onChange={(e) => setMonth(e.target.value)} className="num max-w-[12rem]" /></Field>}
      <DataTable caption="Exchange rates" rows={data} rowKey={(r) => r.currency} columns={[
        { key: 'c', header: 'Currency', cell: (r) => <span className="num font-medium">{r.currency}</span> },
        { key: 'r', header: 'USD per unit', align: 'end', cell: (r) => (canPublish ? <Input aria-label={`Rate for ${r.currency}`} className="num ms-auto h-9 w-36 text-end" value={edit[r.currency] ?? r.usd_per_unit} onChange={(e) => setEdit({ ...edit, [r.currency]: e.target.value })} /> : <span className="num">{r.usd_per_unit}</span>) },
        { key: 'm', header: 'Month-end', cell: (r) => <span className="num text-muted">{formatMonth(r.month)}</span> },
        { key: 's', header: '', align: 'end', cell: (r) => (edit[r.currency] !== undefined && edit[r.currency] !== r.usd_per_unit ? <Button size="sm" onClick={() => save.run({ currency: r.currency, rate: edit[r.currency]! })}>Publish</Button> : null) },
      ]} />
    </div>
  )
}
