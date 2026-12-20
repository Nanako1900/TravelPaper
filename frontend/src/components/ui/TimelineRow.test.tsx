import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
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

  it('keeps the line breaks of a note and folds a long one, with 展开全文 outside the row button', async () => {
    const note = ['第一段。', '第二段。', '第三段。', '第四段。', '第五段，最后一段。'].join('\n\n')
    const { container } = render(
      <TimelineRow time={{ kind: 'exact', start: '18:00' }} title="泡温泉" note={note} onOpen={() => undefined} />,
    )
    const body = container.querySelector('.whitespace-pre-line')
    expect(body).toHaveClass('line-clamp-4')
    expect(body?.textContent).toBe('第一段。\n第二段。\n第三段。\n第四段。\n第五段，最后一段。')
    const more = screen.getByRole('button', { name: '展开全文' })
    expect(screen.getByRole('button', { name: /泡温泉/ })).not.toContainElement(more)
    await userEvent.click(more)
    expect(body).not.toHaveClass('line-clamp-4')
    expect(body?.textContent).toBe(note)
    expect(screen.getByRole('button', { name: '收起' })).toHaveAttribute('aria-expanded', 'true')
  })

  it('does not fold a short note, and shows a period as a label with its hint', () => {
    render(
      <TimelineRow
        time={{ kind: 'period', label: '中午' }}
        title="拉面"
        note={'一行\n两行'}
        timeHint="中午的安排，实际在 18:00 之前"
      />,
    )
    expect(screen.queryByRole('button', { name: '展开全文' })).not.toBeInTheDocument()
    expect(screen.getByText('中午')).toHaveClass('border-dashed')
    expect(screen.getByText('中午的安排，实际在 18:00 之前')).toBeInTheDocument()
  })
})
