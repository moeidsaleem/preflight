import { screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { renderApp } from '@/test/utils'

const version = vi.fn()
vi.mock('@/api', () => ({ api: { version: () => version() }, MOCK: true }))
import { DemoChip } from './demo-chip'

describe('DemoChip', () => {
  beforeEach(() => version.mockReset())

  it('says what demo mode changes, in one sentence, when the server reports demo_mode', async () => {
    version.mockResolvedValue({ demo_mode: true })
    renderApp(<DemoChip />)
    expect(await screen.findByText('Reviewer demo environment')).toBeInTheDocument()
    expect(screen.getByText(/people switcher, sample AI readings of uploaded documents and invented seeded data/)).toBeInTheDocument()
  })

  it('falls back to the AI reader mode until /version carries demo_mode', async () => {
    version.mockResolvedValue({ ai_mode: 'demo' })
    renderApp(<DemoChip />)
    expect(await screen.findByTestId('demo-banner')).toBeInTheDocument()
  })

  it('shows nothing on a production server', async () => {
    version.mockResolvedValue({ demo_mode: false, ai_mode: 'claude' })
    renderApp(<DemoChip />)
    await waitFor(() => expect(version).toHaveBeenCalled())
    expect(screen.queryByTestId('demo-banner')).toBeNull()
  })
})
