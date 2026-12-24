import { act, screen, waitFor, within } from '@testing-library/react'
import { http } from 'msw'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { routes } from '@/app/paths'
import { pngFile, storedAttachment, useFetchUploads } from '@/features/attachments/testUtils'
import { memoryOutboxStore, setOutboxStore } from '@/features/outbox/store'
import { SAMPLE_ATTACHMENTS as A } from '@/mocks/fixtures/sampleAttachments'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { db } from '@/mocks/db'
import { api, apiError } from '@/mocks/http'
import { server } from '@/mocks/server'
import { holdResponse } from '@/test/holdResponse'
import { renderApp } from '@/test/render'
import { dbItem, tripDay } from '@/test/sampleData'
import { openAddSheet } from './testUtils'

const path = routes.ledger(SAMPLE.bookId)
type User = ReturnType<typeof renderApp>['user']

const named = (description: string) => db.expenses.filter((e) => e.description === description)

let store: ReturnType<typeof memoryOutboxStore>
beforeEach(() => {
  store = memoryOutboxStore()
  setOutboxStore(store)
})
afterEach(() => setOutboxStore(undefined))

/** 记下 with the answer held back, then the sheet closed. */
async function recordAndClose(user: User, sheet: HTMLElement, status = 201) {
  await user.type(within(sheet).getByLabelText('金额'), '1280')
  await user.type(within(sheet).getByLabelText('说明'), '便利店')
  const { answered, release } = holdResponse('POST')
  await user.click(within(sheet).getByRole('button', { name: '记下' }))
  expect(await answered).toBe(status)
  await user.click(within(sheet).getByRole('button', { name: '关闭面板' }))
  return release
}

/** Another expense, being edited when the late answer comes. */
async function editDinner(user: User) {
  await user.click(await screen.findByRole('button', { name: '看「河边晚饭」' }))
  const sheet = within(await screen.findByRole('dialog', { name: '改这笔账' }))
  const what = sheet.getByLabelText('说明')
  await user.type(what, '（补）')
  const untouched = () => {
    expect(what).toBeInTheDocument()
    expect(what).toHaveValue('河边晚饭（补）')
  }
  return { sheet, untouched }
}

describe('记一笔 answered after the sheet was closed', () => {
  useFetchUploads()

  it('still uploads the receipt, and leaves the sheet opened since alone', async () => {
    const { user } = renderApp(path)
    const add = await openAddSheet(user)
    await user.upload(within(add).getByLabelText('拍小票'), pngFile('小票.png'))
    const release = await recordAndClose(user, add)
    const other = await editDinner(user)
    await release()
    await waitFor(() => expect(named('便利店')[0]?.attachment_ids).toHaveLength(1))
    expect(await screen.findByText('已记下')).toBeInTheDocument()
    other.untouched()
  })

  it('says so when the receipt did not go up', async () => {
    server.use(http.post(api('/books/:bookId/attachments'), () => apiError('internal')))
    const { user } = renderApp(path)
    const add = await openAddSheet(user)
    await user.upload(within(add).getByLabelText('拍小票'), pngFile('小票.png'))
    const release = await recordAndClose(user, add)
    await release()
    expect(await screen.findByText(/^账记下了，小票没传上：/)).toBeInTheDocument()
    expect(named('便利店')).toHaveLength(1)
  })

  it('says why it was refused outside the sheet opened since', async () => {
    server.use(http.post(api('/books/:bookId/expenses'), () => apiError('book_archived')))
    const { user } = renderApp(path)
    const release = await recordAndClose(user, await openAddSheet(user), 409)
    const other = await editDinner(user)
    await release()
    expect(other.sheet.queryByRole('alert')).not.toBeInTheDocument()
    expect(screen.getByText('这本书已归档，只能看，不能改。')).toBeInTheDocument()
    other.untouched()
  })

  it('files the 待整理 picture onto it, also after I left the page', async () => {
    const { user, router } = renderApp(routes.inbox(SAMPLE.bookId))
    await user.click(within(await screen.findByRole('region', { name: '2 张' })).getAllByRole('button')[0]!)
    await user.click(await screen.findByRole('button', { name: '记成一笔账' }))
    const add = await screen.findByRole('dialog', { name: '记一笔' })
    const release = await recordAndClose(user, add)
    await act(() => router.navigate(path))
    const other = await editDinner(user)
    await release()
    await waitFor(() => expect(named('便利店')[0]?.attachment_ids).toEqual([A.inboxReceipt]))
    expect(storedAttachment(A.inboxReceipt)).toMatchObject({ role: 'receipt' })
    other.untouched()
  })
})

describe('记成一笔账 on a 待整理 picture that is already being recorded', () => {
  const SENT = '这一笔刚才已经发出去了，关掉这里看结果。'

  async function openPicture(user: User) {
    await user.click(within(await screen.findByRole('region', { name: '2 张' })).getAllByRole('button')[0]!)
    await user.click(await screen.findByRole('button', { name: '记成一笔账' }))
    return screen.findByRole('dialog', { name: '记一笔' })
  }
  async function record(user: User, sheet: HTMLElement) {
    await user.type(within(sheet).getByLabelText('金额'), '1280')
    await user.type(within(sheet).getByLabelText('说明'), '便利店')
    await user.click(within(sheet).getByRole('button', { name: '记下' }))
  }

  it('is not recorded a second time, before or after the first answer', async () => {
    const { user } = renderApp(routes.inbox(SAMPLE.bookId))
    const release = await recordAndClose(user, await openPicture(user))
    const again = await openPicture(user)
    await record(user, again)
    expect(await within(again).findByRole('alert')).toHaveTextContent(SENT)
    await release()
    await waitFor(() => expect(named('便利店')[0]?.attachment_ids).toEqual([A.inboxReceipt]))
    await user.click(within(again).getByRole('button', { name: '记下' }))
    expect(await within(again).findByRole('alert')).toHaveTextContent(SENT)
    expect(named('便利店')).toHaveLength(1)
  })

  it('is not recorded a second time from the page opened again while the picture is still being filed', async () => {
    let file = () => {}
    const held = new Promise<void>((resolve) => (file = resolve))
    const asked = vi.fn()
    server.use(
      // Answers nothing itself: the next handler files the picture, once let go.
      http.post(api('/books/:bookId/attachments/:id/file'), async () => {
        asked()
        await held
      }),
    )
    const { user, router } = renderApp(routes.inbox(SAMPLE.bookId))
    const release = await recordAndClose(user, await openPicture(user))
    await release()
    await waitFor(() => expect(asked).toHaveBeenCalled())
    await act(() => router.navigate(path))
    await screen.findByRole('heading', { level: 1, name: '账本' })
    await act(() => router.navigate(routes.inbox(SAMPLE.bookId)))
    const again = await openPicture(user)
    await record(user, again)
    expect(await within(again).findByRole('alert')).toHaveTextContent(SENT)
    file()
    await waitFor(() => expect(named('便利店')[0]?.attachment_ids).toEqual([A.inboxReceipt]))
    expect(named('便利店')).toHaveLength(1)
  })

  it('can be recorded again after the first was refused', async () => {
    server.use(http.post(api('/books/:bookId/expenses'), () => apiError('book_archived'), { once: true }))
    const { user } = renderApp(routes.inbox(SAMPLE.bookId))
    const release = await recordAndClose(user, await openPicture(user), 409)
    await release()
    await record(user, await openPicture(user))
    await waitFor(() => expect(named('便利店')[0]?.attachment_ids).toEqual([A.inboxReceipt]))
  })

  it('can be recorded again after the first was taken back', async () => {
    const { user } = renderApp(routes.inbox(SAMPLE.bookId))
    const release = await recordAndClose(user, await openPicture(user))
    await release()
    expect(await screen.findByText('已记一笔，小票也挂上了')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '撤回' }))
    const again = await openPicture(user)
    expect(named('便利店')).toHaveLength(0)
    await record(user, again)
    await waitFor(() => expect(named('便利店')[0]?.attachment_ids).toEqual([A.inboxReceipt]))
    expect(named('便利店')).toHaveLength(1)
  })
})

describe('记这一项的花费 on an item whose expense is already being recorded', () => {
  it('waits for the answer, then takes another one', async () => {
    const { user } = renderApp(routes.day(SAMPLE.bookId, tripDay(3)))
    await user.click(await screen.findByRole('button', { name: /手作工坊/ }))
    const openItem = async () => {
      await user.click(await screen.findByRole('button', { name: '记这一项的花费' }))
      return screen.findByRole('dialog', { name: '记一笔' })
    }
    const release = await recordAndClose(user, await openItem())
    const again = await openItem()
    await user.type(within(again).getByLabelText('金额'), '900')
    await user.click(within(again).getByRole('button', { name: '记下' }))
    expect(await within(again).findByRole('alert')).toHaveTextContent('这一项刚才记的那笔还没有结果，等一下再记。')
    const ofItem = () => db.expenses.filter((e) => e.item_id === dbItem('手作工坊').id).map((e) => e.amount.amount)
    const before = ofItem()
    expect(before).toContain(1280)
    expect(before).not.toContain(900)
    await release()
    await user.click(within(again).getByRole('button', { name: '记下' }))
    await waitFor(() => expect(ofItem()).toEqual([...before, 900]))
  })
})

describe('改一改 on an unsent expense, answered after the sheet was closed', () => {
  const unsent = () =>
    store.items.set('k', {
      key: 'k',
      owner: SAMPLE.userId,
      bookId: SAMPLE.bookId,
      body: {
        date: '2026-12-28',
        description: '便利店',
        category: 'food',
        amount: { amount: 1000, currency: 'JPY' },
        charged: null,
        payers: [{ member_id: SAMPLE.members.me, amount: 1000 }],
        split: { mode: 'personal', parts: [{ member_id: SAMPLE.members.me }] },
        item_id: null,
        booking_id: null,
        tax_refund: null,
      },
      createdAt: 1,
      state: 'failed',
      firstSentAt: null,
      tries: 0,
      nextTryAt: 0,
      error: null,
      receipt: null,
      created: null,
    })

  async function openUnsent(user: User) {
    const pending = await screen.findByRole('region', { name: '还没同步' })
    await user.click(within(pending).getByRole('button', { name: /看没同步的一笔/ }))
    await user.click(await screen.findByRole('button', { name: '改一改' }))
    return within(await screen.findByRole('dialog', { name: '记一笔' }))
  }

  it('drops the unsent one, and cannot be recorded a second time meanwhile', async () => {
    unsent()
    const { user } = renderApp(path)
    const sheet = await openUnsent(user)
    const { answered, release } = holdResponse('POST')
    await user.click(sheet.getByRole('button', { name: '记下' }))
    expect(await answered).toBe(201)
    await user.click(sheet.getByRole('button', { name: '关闭面板' }))
    const again = await openUnsent(user)
    await user.click(again.getByRole('button', { name: '记下' }))
    expect(await again.findByRole('alert')).toHaveTextContent('这一笔刚才已经发出去了')
    await release()
    await waitFor(() => expect(store.items.size).toBe(0))
    await user.click(again.getByRole('button', { name: '记下' }))
    expect(named('便利店')).toHaveLength(1)
  })
})
