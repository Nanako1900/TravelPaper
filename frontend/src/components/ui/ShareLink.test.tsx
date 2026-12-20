import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { renderWithProviders } from '@/test/render'
import { ShareLink } from './ShareLink'

const url = 'https://example.test/join/abc'

afterEach(() => {
  delete (navigator as { share?: unknown }).share
})

describe('ShareLink', () => {
  it('copies the link and says so', async () => {
    const { user } = renderWithProviders(<ShareLink url={url} />)
    expect(screen.queryByRole('button', { name: '分享…' })).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '复制链接' }))
    expect(await screen.findByText('链接已复制。')).toBeInTheDocument()
    expect(await navigator.clipboard.readText()).toBe(url)
  })

  it('says how to copy by hand when the clipboard refuses', async () => {
    const user = userEvent.setup()
    vi.spyOn(navigator.clipboard, 'writeText').mockRejectedValue(new Error('denied'))
    renderWithProviders(<ShareLink url={url} />)
    await user.click(screen.getByRole('button', { name: '复制链接' }))
    expect(await screen.findByText('没能复制。长按上面的链接，选「全选」再拷贝。')).toBeInTheDocument()
  })

  it('opens the system share sheet where there is one', async () => {
    const share = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'share', { value: share, configurable: true })
    const { user } = renderWithProviders(<ShareLink url={url} title="邀请同行人" primary />)
    await user.click(screen.getByRole('button', { name: '分享…' }))
    expect(share).toHaveBeenCalledWith({ url, title: '邀请同行人' })
  })

  it('says nothing when the share sheet is closed without sharing', async () => {
    const share = vi.fn().mockRejectedValue(new DOMException('cancelled', 'AbortError'))
    Object.defineProperty(navigator, 'share', { value: share, configurable: true })
    const { user, container } = renderWithProviders(<ShareLink url={url} />)
    await user.click(screen.getByRole('button', { name: '分享…' }))
    expect(share).toHaveBeenCalled()
    expect(container.querySelector('[role="status"]')).toHaveTextContent('')
  })
})
