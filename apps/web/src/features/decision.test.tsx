import { fireEvent, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { ApprovalCard } from '@/api/types'
import { renderApp } from '@/test/utils'

const reject = vi.fn()
vi.mock('@/api', async () => {
  class ApiError extends Error { status = 400; type = 'x'; detail = '' }
  return { api: { reject: (...a: unknown[]) => reject(...a), approve: vi.fn() }, ApiError, MOCK: true }
})

import { RejectSheet, SlideToApprove } from './decision'

const card = { step: { id: 'step-1' }, request: { id: 'r1', number: 'PF-2601', version: 4, revision: { content_hash: 'h' } } } as unknown as ApprovalCard

describe('SlideToApprove', () => {
  it('exposes a slider with a value and completes from the keyboard (every gesture has an equivalent)', async () => {
    const done = vi.fn()
    renderApp(<SlideToApprove onComplete={done} />)
    const thumb = screen.getByRole('slider', { name: /slide to approve/i })
    expect(thumb).toHaveAttribute('aria-valuemin', '0')
    expect(thumb).toHaveAttribute('aria-valuemax', '100')
    thumb.focus()
    fireEvent.keyDown(thumb, { key: 'ArrowRight' })
    expect(Number(thumb.getAttribute('aria-valuenow'))).toBeGreaterThan(0)
    expect(done).not.toHaveBeenCalled()
    fireEvent.keyDown(thumb, { key: 'Enter' })
    expect(done).toHaveBeenCalledTimes(1)
  })
  it('labels the hold variant so people know the end is not enough', () => {
    renderApp(<SlideToApprove onComplete={() => {}} requiresHold />)
    expect(screen.getByRole('slider', { name: /hold/i })).toBeInTheDocument()
    expect(screen.getByText('Hold to approve')).toBeInTheDocument()
  })
  it('knows its direction for RTL pages', () => {
    renderApp(<SlideToApprove onComplete={() => {}} />)
    expect(screen.getByTestId('slide-track')).toHaveAttribute('data-direction', 'ltr')
  })
})

describe('RejectSheet', () => {
  beforeEach(() => reject.mockReset())
  it('blocks a rejection without a reason and says why', async () => {
    renderApp(<RejectSheet card={card} open onOpenChange={() => {}} />)
    await userEvent.click(screen.getByTestId('reject-confirm'))
    expect(await screen.findByTestId('reject-reason-error')).toHaveTextContent(/reason is required/i)
    expect(reject).not.toHaveBeenCalled()
  })
  it('sends the reason and the request version when given one', async () => {
    reject.mockResolvedValue({})
    renderApp(<RejectSheet card={card} open onOpenChange={() => {}} />)
    await userEvent.click(screen.getByRole('button', { name: 'Need a quote' }))
    await userEvent.type(screen.getByTestId('reject-reason'), ' from two suppliers')
    await userEvent.click(screen.getByTestId('reject-confirm'))
    await waitFor(() => expect(reject).toHaveBeenCalledTimes(1))
    const [stepId, body, meta] = reject.mock.calls[0]!
    expect(stepId).toBe('step-1')
    expect(body.reason).toBe('Need a quote from two suppliers')
    expect(body.preset).toBe('need_quote')
    expect(meta.version).toBe(4)
    expect(typeof meta.key).toBe('string')
  })
})
