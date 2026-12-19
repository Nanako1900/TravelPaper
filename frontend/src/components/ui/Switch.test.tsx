import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { describe, expect, it } from 'vitest'
import { Switch } from './Switch'

function Harness() {
  const [on, setOn] = useState(false)
  return <Switch checked={on} onChange={setOn} label="只看经 AI 的" description="说明" />
}

describe('Switch', () => {
  it('is a labelled switch that toggles by click, Space and Enter', async () => {
    const user = userEvent.setup()
    render(<Harness />)
    const sw = screen.getByRole('switch', { name: '只看经 AI 的' })
    expect(sw).toHaveAttribute('aria-checked', 'false')
    expect(sw).toHaveAccessibleDescription('说明')

    await user.click(sw)
    expect(sw).toHaveAttribute('aria-checked', 'true')

    await user.keyboard(' ')
    expect(sw).toHaveAttribute('aria-checked', 'false')

    await user.keyboard('{Enter}')
    expect(sw).toHaveAttribute('aria-checked', 'true')
  })

  it('does nothing when disabled', async () => {
    const user = userEvent.setup()
    let calls = 0
    render(<Switch checked={false} onChange={() => (calls += 1)} label="x" disabled />)
    await user.click(screen.getByRole('switch'))
    expect(calls).toBe(0)
  })
})
