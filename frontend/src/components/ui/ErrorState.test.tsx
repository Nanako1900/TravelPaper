import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { ErrorState } from './ErrorState'

describe('ErrorState', () => {
  it('shows 重试 as working until the refetch settles, so a slow retry does not look ignored', async () => {
    let settle: () => void = () => undefined
    const retry = () => new Promise<void>((r) => (settle = r))
    render(<ErrorState error={new Error('x')} onRetry={retry} />)
    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    expect(screen.getByRole('button', { name: '重试' })).toHaveAttribute('aria-busy', 'true')
    settle()
    await screen.findByRole('button', { name: '重试' }, { timeout: 2000 }).then(async (b) => {
      await new Promise((r) => setTimeout(r, 600))
      expect(b).not.toHaveAttribute('aria-busy')
    })
  })
})
