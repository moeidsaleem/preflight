import { screen, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { renderApp } from '@/test/utils'
import type { RequestDetail, Step } from '@/api/types'
import { ApprovalRail, RailPill } from './rail'

const user = (n: string) => ({ id: n, display_name: n })
const step = (o: Partial<Step> & Pick<Step, 'id' | 'kind' | 'status'>): Step => ({ seq: 1, approver: user('x'), ...o })
const base = { requester: user('Priya Nair'), created_at: '2026-12-06T08:00:00Z', submitted_at: '2026-12-06T08:00:00Z', payments: [] }

describe('ApprovalRail', () => {
  it('marks done, current and waiting steps and shows the skipped reason', () => {
    renderApp(<ApprovalRail detail={{ ...base, status: 'in_review', steps: [
      step({ id: 'a', kind: 'line_manager', status: 'approved', approver: user('Nadia Frost') }),
      step({ id: 'b', kind: 'coo', status: 'skipped', approver: user('Nadia Frost'), skip_reason: 'Nadia Frost already approves in step 1' }),
      step({ id: 'c', kind: 'it', status: 'pending', approver: user('Daniel Reyes') }),
    ] } as unknown as RequestDetail} />)
    const steps = screen.getAllByTestId('rail-step')
    expect(steps.map((s) => s.getAttribute('data-status'))).toEqual(['approved', 'skipped', 'pending'])
    expect(screen.getByText('Nadia Frost already approves in step 1')).toBeInTheDocument()
    expect(within(steps[2]!).getByText('Waiting for decision')).toBeInTheDocument()
  })
  it('shows who approved on behalf of whom', () => {
    renderApp(<ApprovalRail detail={{ ...base, status: 'approved', steps: [
      step({ id: 'a', kind: 'coo', status: 'approved', approver: user('Nadia Frost'), decided_by: user('Omar Haddad'), on_behalf_of: user('Nadia Frost') }),
    ] } as unknown as RequestDetail} />)
    expect(screen.getByText('Approved by Omar Haddad on behalf of Nadia Frost')).toBeInTheDocument()
  })
  it('keeps the previous round out of the way but visible', () => {
    renderApp(<ApprovalRail detail={{ ...base, status: 'revision_pending', steps: [
      step({ id: 'old', kind: 'line_manager', status: 'superseded', superseded: true, approver: user('Priya Nair') }),
      step({ id: 'new', kind: 'line_manager', status: 'pending', approver: user('Priya Nair') }),
    ] } as unknown as RequestDetail} />)
    expect(screen.getByText(/Previous round/)).toBeInTheDocument()
    expect(screen.getAllByTestId('rail-step')).toHaveLength(1)
  })
})

describe('RailPill', () => {
  it('reads "2 of 3" and exposes it to assistive tech', () => {
    renderApp(<RailPill rail={{ done: 2, total: 3 }} status="in_review" />)
    expect(screen.getByLabelText('2 of 3 steps done')).toBeInTheDocument()
  })
})
