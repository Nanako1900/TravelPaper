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

describe('DateStrip on a long trip', () => {
  const twoWeeks = Array.from({ length: 14 }, (_, i) => `2030-03-${String(i + 1).padStart(2, '0')}`)

  function LongHarness() {
    const [sel, setSel] = useState(twoWeeks[0] as string)
    return <DateStrip dates={twoWeeks} selected={sel} onSelect={setSel} />
  }

  /** jsdom has no layout: give the strip a 300px window and each day a 48px button 54px apart. */
  function layOut() {
    const strip = screen.getByRole('group', { name: '选择日期' })
    Object.defineProperty(strip, 'clientWidth', { configurable: true, value: 300 })
    screen.getAllByRole('button').forEach((b, i) => {
      Object.defineProperty(b, 'offsetLeft', { configurable: true, value: i * 54 })
      Object.defineProperty(b, 'offsetWidth', { configurable: true, value: 48 })
    })
    return strip
  }

  const inView = (strip: HTMLElement, button: HTMLElement) =>
    button.offsetLeft >= strip.scrollLeft && button.offsetLeft + button.offsetWidth <= strip.scrollLeft + 300

  it('scrolls sideways instead of squeezing 14 days into the width', () => {
    render(<LongHarness />)
    const strip = screen.getByRole('group', { name: '选择日期' })
    expect(strip).toHaveClass('overflow-x-auto')
    for (const b of screen.getAllByRole('button')) expect(b).toHaveClass('min-w-[48px]')
  })

  it('keeps the selected day in view as the selection moves', async () => {
    const user = userEvent.setup()
    render(<LongHarness />)
    const strip = layOut()
    expect(strip.scrollLeft).toBe(0)

    await user.tab()
    await user.keyboard('{End}')
    const last = screen.getByRole('button', { name: '3/14 周四' })
    expect(last).toHaveAttribute('aria-pressed', 'true')
    expect(strip.scrollLeft).toBeGreaterThan(0)
    expect(inView(strip, last)).toBe(true)

    await user.keyboard('{Home}')
    expect(strip.scrollLeft).toBe(0)

    for (let i = 0; i < 7; i++) await user.keyboard('{ArrowRight}')
    const eighth = screen.getByRole('button', { name: '3/8 周五' })
    expect(eighth).toHaveAttribute('aria-pressed', 'true')
    expect(inView(strip, eighth)).toBe(true)
  })
})
