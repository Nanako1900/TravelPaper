import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createMemoryRouter } from 'react-router'
import { RouterProvider } from 'react-router/dom'
import { describe, expect, it, vi } from 'vitest'
import { AppErrorPage } from './AppErrorPage'

function Broken(): never {
  throw new Error('chunk gone')
}

describe('AppErrorPage', () => {
  it('says the page did not open and offers a reload, since the home-screen app has no reload button', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    const reload = vi.fn()
    vi.stubGlobal('location', { ...window.location, reload, assign: vi.fn() })
    const router = createMemoryRouter([{ path: '/', element: <Broken />, errorElement: <AppErrorPage /> }])
    render(<RouterProvider router={router} />)

    expect(await screen.findByRole('heading', { name: '这一页没能打开' })).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '重新加载' }))
    expect(reload).toHaveBeenCalled()
    expect(screen.getByRole('button', { name: '回到我的旅书' })).toBeInTheDocument()
    vi.unstubAllGlobals()
  })
})
