import { screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { renderApp } from '@/test/utils'

vi.mock('@tanstack/react-router', () => ({ Link: ({ children }: { children: React.ReactNode }) => <a href="/">{children}</a> }))
import { AllClear } from './inbox'

describe('inbox end state', () => {
  it('ends the deck with "All clear"', () => {
    renderApp(<AllClear />)
    expect(screen.getByTestId('all-clear')).toHaveTextContent('All clear')
  })
})
