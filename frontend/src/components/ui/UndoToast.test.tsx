import { act, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { UNDO_TOAST_DEFAULT_MS, UndoToastProvider } from './UndoToast'
import { useUndoToast, type UndoToastOptions } from './undoToastContext'

function Trigger(props: UndoToastOptions) {
  const toast = useUndoToast()
  return <button onClick={() => toast.show(props)}>触发</button>
}

describe('UndoToast', () => {
  beforeEach(() => vi.useFakeTimers({ shouldAdvanceTime: true }))
  afterEach(() => vi.useRealTimers())

  const setup = (props: UndoToastOptions) => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime.bind(vi) })
    render(
      <UndoToastProvider>
        <Trigger {...props} />
      </UndoToastProvider>,
    )
    return user
  }

  it('announces the message in a polite live region and offers 撤回', async () => {
    const onUndo = vi.fn()
    const user = setup({ message: '已保存', onUndo })
    await user.click(screen.getByRole('button', { name: '触发' }))
    expect(screen.getByRole('status')).toHaveTextContent('已保存')
    await user.click(screen.getByRole('button', { name: '撤回' }))
    expect(onUndo).toHaveBeenCalledOnce()
    // Until the result toast replaces it, it says the undo is on the way, with no second 撤回.
    expect(screen.getByRole('status')).toHaveTextContent('正在撤回…')
    expect(screen.queryByRole('button', { name: '撤回' })).not.toBeInTheDocument()
    act(() => vi.advanceTimersByTime(20_000))
    expect(screen.getByRole('status')).toBeEmptyDOMElement()
  })

  it('disappears after the default duration', async () => {
    const user = setup({ message: '已保存', onUndo: () => {} })
    await user.click(screen.getByRole('button', { name: '触发' }))
    act(() => vi.advanceTimersByTime(UNDO_TOAST_DEFAULT_MS - 100))
    expect(screen.getByRole('status')).toHaveTextContent('已保存')
    act(() => vi.advanceTimersByTime(200))
    expect(screen.getByRole('status')).toBeEmptyDOMElement()
  })

  it('pauses while the undo button has focus', async () => {
    const user = setup({ message: '已保存', onUndo: () => {}, durationMs: 1000 })
    await user.click(screen.getByRole('button', { name: '触发' }))
    act(() => screen.getByRole('button', { name: '撤回' }).focus())
    act(() => vi.advanceTimersByTime(5000))
    expect(screen.getByRole('status')).toHaveTextContent('已保存')
  })

  it('has no undo button when there is nothing to undo', async () => {
    const user = setup({ message: '已撤回' })
    await user.click(screen.getByRole('button', { name: '触发' }))
    expect(screen.queryByRole('button', { name: '撤回' })).not.toBeInTheDocument()
  })
})
