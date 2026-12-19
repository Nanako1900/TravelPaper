import { render, screen } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { describe, expect, it } from 'vitest'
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
  ])('%s lights only %s', (path, tab) => {
    renderAt(path)
    expect(current()).toEqual([tab])
  })
})
