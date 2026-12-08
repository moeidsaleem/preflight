import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { renderApp } from '@/test/utils'
import { DataTable } from './data'

const rows = [{ id: 'b', n: 20 }, { id: 'a', n: 5 }, { id: 'c', n: 12 }]

describe('DataTable', () => {
  it('sorts by a column, announces it, and flips on a second click', async () => {
    renderApp(<DataTable caption="Numbers" rows={rows} rowKey={(r) => r.id} columns={[{ key: 'n', header: 'Amount', sort: (a, b) => a.n - b.n, cell: (r) => r.n }]} />)
    const th = screen.getByRole('columnheader', { name: /amount/i })
    expect(th).toHaveAttribute('aria-sort', 'none')
    await userEvent.click(within(th).getByRole('button'))
    expect(th).toHaveAttribute('aria-sort', 'ascending')
    expect(screen.getAllByRole('row').slice(1).map((r) => r.textContent)).toEqual(['5', '12', '20'])
    await userEvent.click(within(th).getByRole('button'))
    expect(th).toHaveAttribute('aria-sort', 'descending')
    expect(screen.getAllByRole('row').slice(1).map((r) => r.textContent)).toEqual(['20', '12', '5'])
  })
  it('has an accessible caption', () => {
    renderApp(<DataTable caption="Spend by site" rows={rows} rowKey={(r) => r.id} columns={[{ key: 'n', header: 'N', cell: (r) => r.n }]} />)
    expect(screen.getByRole('table', { name: 'Spend by site' })).toBeInTheDocument()
  })
})
