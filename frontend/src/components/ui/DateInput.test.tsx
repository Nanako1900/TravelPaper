import { fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { describe, expect, it } from 'vitest'
import { DateInput } from './DateInput'

function Harness({ start }: { start: string }) {
  const [value, setValue] = useState(start)
  return (
    <>
      <label htmlFor="d">日期</label>
      <DateInput id="d" value={value} onChange={(e) => setValue(e.target.value)} />
    </>
  )
}

describe('DateInput', () => {
  it('shows the date in Chinese whatever the phone’s language, over a real date input', () => {
    render(<Harness start="2026-12-20" />)
    expect(screen.getByText('2026年12月20日 周日')).toBeInTheDocument()
    const input = screen.getByLabelText('日期')
    expect(input).toHaveAttribute('type', 'date')
    fireEvent.change(input, { target: { value: '2026-12-21' } })
    expect(screen.getByText('2026年12月21日 周一')).toBeInTheDocument()
  })

  it('says to pick one while empty', () => {
    render(<Harness start="" />)
    expect(screen.getByText('选日期')).toBeInTheDocument()
  })
})
