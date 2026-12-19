import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { Money, MoneyRange } from './Money'

const jpyCny = { local_currency: 'JPY', settle_currency: 'CNY' }
const jpyOnly = { local_currency: 'JPY', settle_currency: 'JPY' }

describe('Money', () => {
  it('renders formatted amounts with tabular digits', () => {
    render(<Money value={{ amount: 1234500, currency: 'JPY' }} book={jpyCny} />)
    const el = screen.getByText('JP¥1,234,500')
    expect(el).toHaveClass('tabular')
  })

  it('writes plain ¥ when the book has only one of JPY and CNY', () => {
    render(<Money value={{ amount: 1234500, currency: 'JPY' }} book={jpyOnly} />)
    expect(screen.getByText('¥1,234,500')).toBeInTheDocument()
  })

  it('renders a signed amount', () => {
    render(<Money value={{ amount: -4400, currency: 'CNY' }} book={jpyCny} signed />)
    expect(screen.getByText('-CN¥44.00')).toBeInTheDocument()
  })

  it('renders a range', () => {
    render(<MoneyRange value={{ min: 210000, max: 250000, currency: 'JPY' }} book={jpyCny} />)
    expect(screen.getByText('JP¥210,000–250,000')).toBeInTheDocument()
  })
})
