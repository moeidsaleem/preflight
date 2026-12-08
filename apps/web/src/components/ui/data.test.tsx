import { screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { renderApp } from '@/test/utils'
import { Amount, StatusBadge } from './data'

describe('Amount', () => {
  it('shows the currency code, grouped digits and a USD line for local currency', () => {
    renderApp(<Amount money={{ amount_minor: 3_500_000_000, currency: 'CDF' }} usd={1_225_000} showUsd />)
    expect(screen.getByText('CDF')).toBeInTheDocument()
    expect(screen.getByText(/35,000,000/)).toBeInTheDocument()
    expect(screen.getByText('USD 12,250')).toBeInTheDocument()
  })
  it('isolates the number as left-to-right so RTL pages do not reorder it', () => {
    const { container } = renderApp(<Amount money={{ amount_minor: 1234, currency: 'USD' }} />)
    const bdi = container.querySelector('bdi')!
    expect(bdi).toHaveAttribute('dir', 'ltr')
  })
  it('does not repeat USD for a USD amount', () => {
    renderApp(<Amount money={{ amount_minor: 100000, currency: 'USD' }} usd={100000} showUsd />)
    expect(screen.getAllByText(/USD/)).toHaveLength(1)
  })
})

describe('StatusBadge', () => {
  it('pairs an icon with a word, never colour alone', () => {
    const { container } = renderApp(<StatusBadge status="rejected" />)
    expect(screen.getByText('Rejected')).toBeInTheDocument()
    expect(container.querySelector('svg')).not.toBeNull()
  })
})
