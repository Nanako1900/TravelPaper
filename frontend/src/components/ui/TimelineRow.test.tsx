import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { TimelineRow } from './TimelineRow'

describe('TimelineRow', () => {
  it('marks the selected row with aria-current as well as the tint', () => {
    render(
      <ul>
        <TimelineRow as="li" time={{ kind: 'exact', start: '09:00' }} title="早市" onOpen={() => undefined} selected />
        <TimelineRow as="li" time={{ kind: 'none' }} title="退房" onOpen={() => undefined} />
      </ul>,
    )
    const [first, second] = screen.getAllByRole('listitem')
    expect(screen.getByRole('button', { name: /早市/ })).toHaveAttribute('aria-current', 'true')
    expect(first).toHaveClass('bg-accent-soft')
    expect(screen.getByRole('button', { name: /退房/ })).not.toHaveAttribute('aria-current')
    expect(second).not.toHaveClass('bg-accent-soft')
  })

  it('puts check hints under the row, outside its button', () => {
    render(
      <TimelineRow
        time={{ kind: 'exact', start: '19:00' }}
        title="河边晚饭"
        onOpen={() => undefined}
        hints={<p>回住处有点晚</p>}
      />,
    )
    const hint = screen.getByText('回住处有点晚')
    expect(screen.getByRole('button', { name: /河边晚饭/ })).not.toContainElement(hint)
  })
})
