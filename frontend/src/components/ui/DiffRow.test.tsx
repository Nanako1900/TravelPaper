import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { DiffList, DiffRow } from './DiffRow'

describe('DiffRow', () => {
  it('spells out the kind, strikes removed titles and says who, via AI', () => {
    render(
      <DiffList>
        <DiffRow kind="remove" title="买点心带回家" context="日程" by="小禾" viaAi />
      </DiffList>,
    )
    expect(screen.getByText('− 删除')).toBeInTheDocument()
    expect(screen.getByText('买点心带回家', { exact: false })).toHaveClass('line-through')
    expect(screen.getByText('日程 ·', { exact: false })).toBeInTheDocument()
    expect(screen.getByText('小禾 · 经 AI')).toBeInTheDocument()
  })

  it('shows changed fields for modify and move, and leaves out "by" when not given', () => {
    render(
      <DiffList>
        <DiffRow kind="move" title="早市" fields={[{ label: '日期', before: '3/4', after: '3/5' }]} />
      </DiffList>,
    )
    expect(screen.getByText('↕ 移动')).toBeInTheDocument()
    expect(screen.getByText('日期：3/4 → 3/5')).toBeInTheDocument()
    expect(screen.getByRole('listitem')).not.toHaveTextContent('经 AI')
  })

  it('can be selected with a labelled checkbox, and restored', async () => {
    const user = userEvent.setup()
    const onChange = vi.fn()
    const onRestore = vi.fn()
    render(
      <DiffList>
        <DiffRow
          kind="modify"
          title="竹林步道"
          select={{ checked: false, onChange, label: '选中：竹林步道' }}
          onRestore={onRestore}
        />
      </DiffList>,
    )
    await user.click(screen.getByRole('checkbox', { name: '选中：竹林步道' }))
    expect(onChange).toHaveBeenCalledTimes(1)
    await user.click(screen.getByRole('button', { name: '恢复' }))
    expect(onRestore).toHaveBeenCalledTimes(1)
  })
})
