import { act, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useRef, useState } from 'react'
import { afterEach, describe, expect, it } from 'vitest'
import { BottomSheet } from './BottomSheet'

function Harness() {
  const [open, setOpen] = useState(false)
  return (
    <>
      <button onClick={() => setOpen(true)}>打开</button>
      <BottomSheet open={open} onClose={() => setOpen(false)} title="改这一条">
        <label>
          标题
          <input />
        </label>
        <button>保存</button>
      </BottomSheet>
    </>
  )
}

describe('BottomSheet', () => {
  it('is a labelled modal dialog that takes focus', async () => {
    const user = userEvent.setup()
    render(<Harness />)
    await user.click(screen.getByRole('button', { name: '打开' }))
    const dialog = screen.getByRole('dialog', { name: '改这一条' })
    expect(dialog).toHaveAttribute('aria-modal', 'true')
    expect(screen.getByRole('button', { name: '关闭面板' })).toHaveFocus()
  })

  it('closes on Escape and returns focus to the opener', async () => {
    const user = userEvent.setup()
    render(<Harness />)
    const opener = screen.getByRole('button', { name: '打开' })
    await user.click(opener)
    await user.keyboard('{Escape}')
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(opener).toHaveFocus()
  })

  it('closes from the close button and the backdrop', async () => {
    const user = userEvent.setup()
    render(<Harness />)
    await user.click(screen.getByRole('button', { name: '打开' }))
    await user.click(screen.getByRole('button', { name: '关闭面板' }))
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: '打开' }))
    await user.click(screen.getByTestId('sheet-backdrop'))
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('keeps Tab inside the sheet', async () => {
    const user = userEvent.setup()
    render(<Harness />)
    await user.click(screen.getByRole('button', { name: '打开' }))
    await user.tab() // input
    await user.tab() // 保存
    expect(screen.getByRole('button', { name: '保存' })).toHaveFocus()
    await user.tab() // wraps
    expect(screen.getByRole('button', { name: '关闭面板' })).toHaveFocus()
    await user.tab({ shift: true })
    expect(screen.getByRole('button', { name: '保存' })).toHaveFocus()
  })

  it('can start on a given field instead of the close button', async () => {
    function WithFocus() {
      const [open, setOpen] = useState(false)
      const ref = useRef<HTMLInputElement>(null)
      return (
        <>
          <button onClick={() => setOpen(true)}>打开</button>
          <BottomSheet open={open} onClose={() => setOpen(false)} title="记一笔" initialFocus={ref}>
            <label>
              金额
              <input ref={ref} />
            </label>
          </BottomSheet>
        </>
      )
    }
    const user = userEvent.setup()
    render(<WithFocus />)
    await user.click(screen.getByRole('button', { name: '打开' }))
    expect(screen.getByLabelText('金额')).toHaveFocus()
  })
})

describe('BottomSheet with the on-screen keyboard up', () => {
  const original = window.visualViewport
  afterEach(() => {
    Object.defineProperty(window, 'visualViewport', { value: original, configurable: true })
  })

  it('fits into the visible area above the keyboard and follows it', async () => {
    const vv = Object.assign(new EventTarget(), { height: window.innerHeight, offsetTop: 0 })
    Object.defineProperty(window, 'visualViewport', { value: vv, configurable: true })
    const user = userEvent.setup()
    render(<Harness />)
    await user.click(screen.getByRole('button', { name: '打开' }))
    const overlay = screen.getByRole('dialog').parentElement as HTMLElement
    expect(overlay).not.toHaveAttribute('data-keyboard')

    act(() => {
      vv.height = window.innerHeight - 300
      vv.offsetTop = 40
      vv.dispatchEvent(new Event('resize'))
    })
    expect(overlay).toHaveAttribute('data-keyboard', 'true')
    expect(overlay.style.height).toBe(`${window.innerHeight - 300}px`)
    expect(overlay.style.top).toBe('40px')
  })
})
