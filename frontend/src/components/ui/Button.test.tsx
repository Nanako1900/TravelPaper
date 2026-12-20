import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { Button } from './Button'

describe('Button', () => {
  it('while busy: disabled against a second tap, aria-busy, and the dots after its label', async () => {
    const onClick = vi.fn()
    const { container, rerender } = render(<Button onClick={onClick}>保存</Button>)
    expect(screen.getByRole('button', { name: '保存' })).not.toHaveAttribute('aria-busy')
    rerender(
      <Button busy onClick={onClick}>
        保存
      </Button>,
    )
    const button = screen.getByRole('button', { name: '保存' })
    expect(button).toBeDisabled()
    expect(button).toHaveAttribute('aria-busy', 'true')
    expect(container.querySelectorAll('.rounded-full')).toHaveLength(3)
    await userEvent.click(button)
    expect(onClick).not.toHaveBeenCalled()
  })
})
