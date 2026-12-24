import { act, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { writeExpense, type ExpensePatch } from '@/api/expenses'
import { routes } from '@/app/paths'
import { SAMPLE_LEDGER } from '@/mocks/fixtures/sampleLedger'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { db } from '@/mocks/db'
import { server } from '@/mocks/server'
import { holdResponse } from '@/test/holdResponse'
import { renderApp } from '@/test/render'
import { stored } from './testUtils'

const E = SAMPLE_LEDGER.expenses
const { me, he } = SAMPLE.members
const LATE = '刚才的改动没有保存，有人先改过。'
const yen = (amount: number) => ({ amount, currency: 'JPY' })

/** Someone else saves the expense first. */
const theySave = (id: string, patch: ExpensePatch) =>
  writeExpense(SAMPLE.bookId, { kind: 'edit', expense: stored(id), patch })

type User = ReturnType<typeof renderApp>['user']

async function openExpense(user: User, title: string) {
  await user.click(await screen.findByRole('button', { name: `看「${title}」` }))
  const sheet = within(await screen.findByRole('dialog', { name: '改这笔账' }))
  const write = async (label: string, text: string) => {
    const input = sheet.getByLabelText(label)
    await user.clear(input)
    if (text) await user.type(input, text)
  }
  const press = async (name: string) => user.click(await sheet.findByRole('button', { name }))
  return { sheet, write, press }
}

async function open(title: string) {
  const { user, router } = renderApp(routes.ledger(SAMPLE.bookId))
  return { user, router, ...(await openExpense(user, title)) }
}

const closed = () => waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

/** The bodies of the PATCHes sent from now on. */
function recordPatches(): unknown[] {
  const sent: unknown[] = []
  server.events.on('request:start', ({ request }) => {
    if (request.method === 'PATCH')
      void request
        .clone()
        .json()
        .then((b) => sent.push(b))
  })
  return sent
}

afterEach(() => server.events.removeAllListeners())

describe('改这笔账 — an answer that comes after the sheet was closed', () => {
  it('a conflict on one expense does not show on another, whose 删除 deletes that other one', async () => {
    const { user, write, press } = await open('市场午饭')
    await theySave(E.lunch, { category: 'other' })
    await write('说明', '早市午饭')
    const { answered, release } = holdResponse('PATCH')
    await press('保存')
    expect(await answered).toBe(409)
    await press('关闭面板')
    const other = await openExpense(user, '河边晚饭')
    await release()
    expect(other.sheet.queryByRole('alert')).not.toBeInTheDocument()
    expect(screen.getByText(LATE)).toBeInTheDocument()
    expect(other.sheet.getByLabelText('说明')).toHaveValue('河边晚饭')
    await other.press('删除')
    await closed()
    expect(db.expenses.some((e) => e.id === E.dinner)).toBe(false)
    expect(stored(E.lunch).description).toBe('市场午饭')
  })

  it('a success does not close the sheet opened since', async () => {
    const { user, write, press } = await open('市场午饭')
    await write('说明', '早市午饭')
    const { answered, release } = holdResponse('PATCH')
    await press('保存')
    expect(await answered).toBe(200)
    await press('关闭面板')
    const other = await openExpense(user, '河边晚饭')
    await other.write('说明', '河边的晚饭')
    const what = other.sheet.getByLabelText('说明')
    await release()
    expect(what).toBeInTheDocument()
    expect(what).toHaveValue('河边的晚饭')
    expect(screen.getByText('已保存')).toBeInTheDocument()
    await other.press('保存')
    await closed()
    expect(stored(E.lunch).description).toBe('早市午饭')
    expect(stored(E.dinner).description).toBe('河边的晚饭')
  })

  it('says it was not saved after the sheet was closed, and opening it again shows what is stored now', async () => {
    const { user, write, press } = await open('市场午饭')
    await theySave(E.lunch, { description: '早市午饭' })
    await write('说明', '我的午饭')
    const { answered, release } = holdResponse('PATCH')
    await press('保存')
    expect(await answered).toBe(409)
    await press('关闭面板')
    await release()
    expect(screen.getByText(LATE)).toBeInTheDocument()
    const again = await openExpense(user, '早市午饭')
    expect(again.sheet.getByLabelText('说明')).toHaveValue('早市午饭')
  })

  it('says it was not saved after I left the page', async () => {
    const { router, write, press } = await open('市场午饭')
    await theySave(E.lunch, { category: 'other' })
    await write('说明', '早市午饭')
    const { answered, release } = holdResponse('PATCH')
    await press('保存')
    expect(await answered).toBe(409)
    await act(() => router.navigate(routes.bookings(SAMPLE.bookId)))
    await closed()
    await release()
    expect(screen.getByText(LATE)).toBeInTheDocument()
  })

  it('says it was not saved after another expense was saved since', async () => {
    const { user, write, press } = await open('市场午饭')
    await theySave(E.lunch, { category: 'other' })
    await write('说明', '早市午饭')
    const { answered, release } = holdResponse('PATCH')
    await press('保存')
    expect(await answered).toBe(409)
    await press('关闭面板')
    const other = await openExpense(user, '河边晚饭')
    await other.write('说明', '河边的晚饭')
    await other.press('保存')
    await closed()
    expect(screen.getByText('已保存')).toBeInTheDocument()
    await release()
    expect(screen.getByText(LATE)).toBeInTheDocument()
    expect(stored(E.dinner).description).toBe('河边的晚饭')
  })

  it('an edit saved in the same expense opened again before the answer: neither one is lost', async () => {
    const { user, write, press } = await open('市场午饭')
    await write('说明', '早市午饭')
    const { answered, release } = holdResponse('PATCH')
    await press('保存')
    expect(await answered).toBe(200)
    await press('关闭面板')
    const again = await openExpense(user, '市场午饭')
    await again.write('金额', '3600')
    await again.press('保存')
    expect(await again.sheet.findByRole('alert')).toHaveTextContent('你刚改过这条')
    await release()
    await again.press('还是用我的')
    await closed()
    expect(stored(E.lunch)).toMatchObject({ description: '早市午饭', amount: yen(3600), payers: [{ amount: 3600 }] })
  })
})

describe('改这笔账 — 还是用我的 keeps what I did not touch', () => {
  it('keeps the refund confirmed by customs when I only changed the shop', async () => {
    const { write, press } = await open('雾川药妆的小物')
    await theySave(E.drugstore, { tax_refund: { status: 'customs_confirmed' } })
    await write('店名', '雾川药妆本店')
    await press('保存')
    await press('还是用我的')
    await closed()
    expect(stored(E.drugstore).tax_refund).toMatchObject({ store: '雾川药妆本店', status: 'customs_confirmed' })
  })

  it('sends what I typed after the conflict appeared', async () => {
    const { sheet, write, press } = await open('市场午饭')
    await theySave(E.lunch, { category: 'other' })
    await write('说明', '早市午饭')
    await press('保存')
    await sheet.findByRole('alert')
    await write('说明', '早市的午饭')
    await write('金额', '3600')
    await press('还是用我的')
    await closed()
    expect(stored(E.lunch)).toMatchObject({ description: '早市的午饭', amount: yen(3600), category: 'other' })
  })

  it('on the same field, mine wins with 还是用我的 and theirs with 用对方的', async () => {
    const { sheet, write, press } = await open('雾川药妆的小物')
    await theySave(E.drugstore, { tax_refund: { store: '雾川药妆东店' } })
    await write('店名', '雾川药妆本店')
    await press('保存')
    await press('用对方的')
    expect(sheet.getByLabelText('店名')).toHaveValue('雾川药妆东店')
    await theySave(E.drugstore, { tax_refund: { store: '雾川药妆西店' } })
    await write('店名', '雾川药妆本店')
    await press('保存')
    await press('还是用我的')
    await closed()
    expect(stored(E.drugstore).tax_refund?.store).toBe('雾川药妆本店')
  })

  it('keeps both of their changes through a second conflict', async () => {
    const { sheet, write, press } = await open('雾川药妆的小物')
    await theySave(E.drugstore, { tax_refund: { status: 'customs_confirmed' } })
    await write('店名', '雾川药妆本店')
    await press('保存')
    await sheet.findByRole('alert')
    await theySave(E.drugstore, { description: '药妆和零食' })
    await press('还是用我的')
    await waitFor(() => expect(sheet.getByRole('alert')).toHaveTextContent('药妆和零食'))
    await press('还是用我的')
    await closed()
    expect(stored(E.drugstore)).toMatchObject({
      description: '药妆和零食',
      tax_refund: { store: '雾川药妆本店', status: 'customs_confirmed' },
    })
  })

  it('sends nothing after I took back all of my changes, and opening it again shows what is stored now', async () => {
    const { user, sheet, write, press } = await open('市场午饭')
    await theySave(E.lunch, { amount: yen(3600) })
    await write('说明', '早市午饭')
    await press('保存')
    await sheet.findByRole('alert')
    await write('说明', '市场午饭')
    const sent = recordPatches()
    await press('还是用我的')
    await closed()
    expect(sent).toEqual([])
    const again = await openExpense(user, '市场午饭')
    expect(again.sheet.getByLabelText('金额')).toHaveValue('3600')
  })
})

describe('改这笔账 — sends only what changed', () => {
  it('clearing a field is a change; the other fields are not sent', async () => {
    const sent = recordPatches()
    const { write, press } = await open('市场午饭')
    await write('说明', '')
    await press('保存')
    await closed()
    expect(sent).toEqual([{ description: null }])
  })

  it('one 退税 field is sent alone', async () => {
    const sent = recordPatches()
    const { write, press } = await open('雾川药妆的小物')
    await write('怎么退回来', '退到卡上')
    await press('保存')
    await closed()
    expect(sent).toEqual([{ tax_refund: { refund_method: '退到卡上' } }])
  })
})

describe('改这笔账 — the amount they changed and who pays or shares that I changed', () => {
  it('who pays goes with the amount I saw (as in the app), so the two add up', async () => {
    const { user, sheet, press } = await open('市场午饭')
    await theySave(E.lunch, { amount: yen(3600) })
    await user.click(within(sheet.getByRole('group', { name: '谁付的' })).getByRole('radio', { name: '小禾' }))
    await press('保存')
    await press('还是用我的')
    await closed()
    expect(stored(E.lunch)).toMatchObject({ amount: yen(3300), payers: [{ member_id: he, amount: 3300 }] })
  })

  it('who shares goes onto the amount they changed', async () => {
    const { user, sheet, press } = await open('市场午饭')
    await theySave(E.lunch, { amount: yen(3600) })
    await user.click(within(sheet.getByRole('group', { name: '谁分' })).getByRole('checkbox', { name: '团团' }))
    await press('保存')
    await press('还是用我的')
    await closed()
    expect(stored(E.lunch)).toMatchObject({
      amount: yen(3600),
      payers: [{ member_id: me, amount: 3600 }],
      split: { mode: 'subset', parts: [{ member_id: me }, { member_id: he }] },
    })
  })
})
