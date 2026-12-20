import { screen, waitFor, within } from '@testing-library/react'
import type userEvent from '@testing-library/user-event'
import { expect } from 'vitest'
import type { Expense } from '@/api/types'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'

type User = ReturnType<typeof userEvent.setup>

/** Start from a ledger with nothing in it (rates stay: 1 JPY = 0.0485 CNY). */
export function emptyLedger(): void {
  db.expenses = []
  db.transfers = []
}

/** Look at the book as another member. */
export function viewAs(memberId: string): void {
  const book = db.books[0]
  if (!book) throw new Error('fixture')
  book.me = memberId
}

export const viewAsHe = () => viewAs(SAMPLE.members.he)

/** The row of `name` in 每个人. */
export function memberRow(name: string): HTMLElement {
  const section = screen.getByRole('region', { name: '每个人' })
  const row = within(section).getByText(name).closest('li')
  if (!row) throw new Error(`no member row ${name}`)
  return row
}

/** Wait until `name`'s net in 每个人 reads `text` (e.g. "+CN¥97.00", "两清"). */
export async function expectNet(name: string, text: string): Promise<void> {
  await waitFor(() => expect(memberRow(name)).toHaveTextContent(text))
}

export async function openAddSheet(user: User): Promise<HTMLElement> {
  await user.click(await screen.findByRole('button', { name: '记一笔' }))
  return screen.findByRole('dialog', { name: '记一笔' })
}

/**
 * Save the open sheet and wait for it to close. A plain 记一笔 stays open on
 * 已记下 (with 再记一笔): this taps 完成 there.
 */
export async function saveSheet(user: User, sheet: HTMLElement, label = '记下'): Promise<void> {
  await user.click(within(sheet).getByRole('button', { name: label }))
  await waitFor(() => {
    const open = screen.queryByRole('dialog')
    expect(!open || within(open).queryByRole('button', { name: '完成' })).toBeTruthy()
  })
  const done = screen.queryByRole('dialog') && within(sheet).queryByRole('button', { name: '完成' })
  if (done) await user.click(done)
  await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
}

/** The avatar picker 谁付的 / 谁分 inside the sheet. */
export function picker(sheet: HTMLElement, legend: '谁付的' | '谁分'): HTMLElement {
  return within(sheet).getByRole('group', { name: legend })
}

export function stored(id: string): Expense {
  const e = db.expenses.find((x) => x.id === id)
  if (!e) throw new Error(`no expense ${id}`)
  return e
}

export function latest(): Expense {
  const e = db.expenses[db.expenses.length - 1]
  if (!e) throw new Error('no expenses')
  return e
}

/** The 明细 row of the expense titled `title`. */
export function expenseRow(title: string): HTMLElement {
  return screen.getByRole('button', { name: `看「${title}」` })
}
