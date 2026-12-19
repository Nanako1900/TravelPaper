import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { describe, expect, it } from 'vitest'
import { DateStrip } from './DateStrip'

const dates = ['2030-03-04', '2030-03-05', '2030-03-06', '2030-03-07']

function Harness({ start = dates[1] as string }) {
  const [sel, setSel] = useState(start)
  return <DateStrip dates={dates} selected={sel} onSelect={setSel} />
}

describe('DateStrip', () => {
  it('marks the selected day as pressed and names each day', () => {
    render(<Harness />)
    expect(screen.getByRole('group', { name: '选择日期' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '3/5 周二' })).toHaveAttribute('aria-pressed', 'true')
    expect(screen.getByRole('button', { name: '3/4 周一' })).toHaveAttribute('aria-pressed', 'false')
  })

  it('selects on click', async () => {
    const user = userEvent.setup()
    render(<Harness />)
    await user.click(screen.getByRole('button', { name: '3/7 周四' }))
    expect(screen.getByRole('button', { name: '3/7 周四' })).toHaveAttribute('aria-pressed', 'true')
  })

  it('has one tab stop and moves with arrow, Home and End keys', async () => {
    const user = userEvent.setup()
    render(<Harness />)
    await user.tab()
    expect(screen.getByRole('button', { name: '3/5 周二' })).toHaveFocus()

    await user.keyboard('{ArrowRight}')
    const wed = screen.getByRole('button', { name: '3/6 周三' })
    expect(wed).toHaveFocus()
    expect(wed).toHaveAttribute('aria-pressed', 'true')

    await user.keyboard('{End}')
    expect(screen.getByRole('button', { name: '3/7 周四' })).toHaveFocus()
    await user.keyboard('{ArrowRight}')
    expect(screen.getByRole('button', { name: '3/7 周四' })).toHaveFocus()

    await user.keyboard('{Home}')
    expect(screen.getByRole('button', { name: '3/4 周一' })).toHaveAttribute('aria-pressed', 'true')

    const tabbable = screen.getAllByRole('button').filter((b) => b.tabIndex === 0)
    expect(tabbable).toHaveLength(1)
  })
})
