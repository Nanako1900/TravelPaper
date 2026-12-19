import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { Money, MoneyRange } from './Money'

describe('Money', () => {
  it('renders formatted amounts with tabular digits', () => {
    render(<Money value={{ amount: 1234500, currency: 'JPY' }} />)
    const el = screen.getByText('JP¥1,234,500')
    expect(el).toHaveClass('tabular')
  })

  it('renders a signed amount', () => {
    render(<Money value={{ amount: -4400, currency: 'CNY' }} signed />)
    expect(screen.getByText('-¥44.00')).toBeInTheDocument()
  })

  it('renders a range', () => {
    render(<MoneyRange value={{ min: 210000, max: 250000, currency: 'JPY' }} />)
    expect(screen.getByText('JP¥210,000–250,000')).toBeInTheDocument()
  })
})
