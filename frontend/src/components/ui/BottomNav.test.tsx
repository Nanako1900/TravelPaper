import { act, render, screen } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { routes } from '@/app/paths'
import { setOutboxSummary } from '@/lib/outboxSummary'
import { BottomNav } from './BottomNav'

const BOOK = 'b1'

function renderAt(pathname: string) {
  const router = createMemoryRouter([{ path: '*', element: <BottomNav bookId={BOOK} pathname={pathname} /> }], {
    initialEntries: [pathname],
  })
  render(<RouterProvider router={router} />)
}

const current = () =>
  screen
    .getAllByRole('link')
    .filter((l) => l.getAttribute('aria-current') === 'page')
    .map((l) => l.textContent)

describe('BottomNav', () => {
  it.each([
    [`/b/${BOOK}`, '今天'],
    [`/b/${BOOK}/activity`, '今天'],
    [`/b/${BOOK}/history`, '今天'],
    [`/b/${BOOK}/inbox`, '今天'],
    [`/b/${BOOK}/days/2030-03-04`, '行程'],
    [`/b/${BOOK}/days/2030-03-04/route`, '行程'],
    [`/b/${BOOK}/bookings`, '行程'],
    [`/b/${BOOK}/ledger`, '账本'],
    [`/b/${BOOK}/ledger/tax-refunds`, '账本'],
    [`/b/${BOOK}/book`, '旅书'],
    [`/b/${BOOK}/album`, '图册'],
    [routes.album(BOOK, { date: '2030-03-04' }).split('?')[0] ?? '', '图册'],
    [`/b/${BOOK}/settings`, '今天'],
    [routes.compare(BOOK, { from: 's1', day: '2030-03-04' }).split(/[?#]/)[0] ?? '', '今天'],
    [routes.bookPages(BOOK), '旅书'],
    [routes.journal(BOOK, '2030-03-04'), '旅书'],
    [routes.shareSettings(BOOK), '旅书'],
  ])('%s lights only %s', (path, tab) => {
    renderAt(path)
    expect(current()).toEqual([tab])
  })
})

describe('BottomNav with the status line', () => {
  const waiting = (count: number) =>
    setOutboxSummary({ count, syncing: false, needsLogin: false, othersWaiting: false })
  const lift = () => document.documentElement.style.getPropertyValue('--nav-status-h')
  afterEach(() => {
    act(() => waiting(0))
    vi.unstubAllGlobals()
  })

  it('keeps it out of the row of tabs, and tells what floats above the bar how tall it is', async () => {
    vi.stubGlobal(
      'ResizeObserver',
      class {
        changed: () => void
        constructor(changed: () => void) {
          this.changed = changed
        }
        observe() {
          this.changed()
        }
        disconnect() {}
      },
    )
    vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(28)
    waiting(1)
    renderAt(`/b/${BOOK}`)
    const status = await screen.findByRole('status')
    const row = screen.getByRole('link', { name: '今天' }).parentElement
    expect(row?.children).toHaveLength(5)
    expect(row).not.toContainElement(status)
    expect(lift()).toBe('28px')
    act(() => waiting(0))
    expect(screen.queryByRole('status')).not.toBeInTheDocument()
    expect(lift()).toBe('')
  })
})
