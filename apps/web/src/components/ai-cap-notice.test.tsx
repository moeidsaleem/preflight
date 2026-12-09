import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { ApiError, aiCapOf } from '@/api/client'
import { AiCapNotice } from './ai-cap-notice'

const userCap = new ApiError(429, 'ai_read_cap_user', 'Daily AI reading limit reached', 'You have used your 20 AI readings for today. Reading starts again at 00:00 UTC, in about 15 h. Until then, enter the details by hand.', undefined, undefined, { scope: 'user', limit: 20, retryAfter: 54000, resetsAt: '2026-12-09T00:00:00Z' })

describe('AI daily cap', () => {
  it('recognises the 429 for either cap and nothing else', () => {
    expect(aiCapOf(userCap)).toMatchObject({ scope: 'user', limit: 20 })
    expect(aiCapOf(new ApiError(429, 'ai_read_cap_global', 'x', 'y', undefined, undefined, { scope: 'global', limit: 200 }))).toMatchObject({ scope: 'global' })
    expect(aiCapOf(new ApiError(429, 'rate_limited', 'x'))).toBeNull()
    expect(aiCapOf(new ApiError(502, 'extraction_failed', 'x'))).toBeNull()
    expect(aiCapOf(new Error('boom'))).toBeNull()
  })

  it('tells the person what happened, until when, and that they can carry on by hand', () => {
    render(<AiCapNotice title="Daily reading limit reached" detail={userCap.detail} resetsAt={userCap.cap?.resetsAt} />)
    const box = screen.getByTestId('ai-cap-notice')
    expect(box).toHaveAttribute('role', 'status')
    expect(box).toHaveTextContent('Daily reading limit reached')
    expect(box).toHaveTextContent('You have used your 20 AI readings for today')
    expect(box).toHaveTextContent('enter the details by hand')
  })
})
