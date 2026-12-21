import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { LegConnector } from './LegConnector'

const book = { local_currency: 'JPY', settle_currency: 'CNY' }
const bus = {
  mode: 'bus' as const,
  minutes: 35,
  cost: { amount: 600, currency: 'JPY' },
  cost_per_person: true,
  note: '2 号站台',
  maps_url: 'https://www.google.com/maps/dir/?api=1',
}

describe('LegConnector', () => {
  it('marks a per-person cost on its own, with no action needed', () => {
    render(<LegConnector leg={bus} book={book} />)
    expect(screen.getByText('每人')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: '看这一段' })).toHaveAttribute('target', '_blank')
  })

  it('leaves the marker out for a total cost and shows the action slot', () => {
    render(<LegConnector leg={{ ...bus, cost_per_person: false }} book={book} action={<button>改这一段</button>} />)
    expect(screen.queryByText('每人')).toBeNull()
    expect(screen.getByRole('button', { name: '改这一段' })).toBeInTheDocument()
  })

  it('takes other words for the marker', () => {
    render(<LegConnector leg={bus} book={book} perPerson="每人 · 共 3 人" />)
    expect(screen.getByText('每人 · 共 3 人')).toBeInTheDocument()
  })

  it('names the line after the mode, for the new general modes too', () => {
    render(<LegConnector leg={{ ...bus, mode: 'high_speed_rail', line: '星风 3 号' }} book={book} />)
    expect(screen.getByText(/高铁 · 星风 3 号 · 约 35 分钟/)).toBeInTheDocument()
  })
})
