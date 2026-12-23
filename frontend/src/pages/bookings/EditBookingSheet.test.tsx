import { focusManager } from '@tanstack/react-query'
import { act, screen, waitFor, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Booking } from '@/api/types'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { api } from '@/mocks/http'
import { server } from '@/mocks/server'
import { holdResponse } from '@/test/holdResponse'
import { renderApp } from '@/test/render'
import { row, stored } from './testUtils'

const LATE = '刚才的改动没有保存，有人先改过。'
const TITLE = '要订什么'
const NOTE = '备注'
const SIM = '办电话卡'
const DINNER = '河边食堂订位'
const sim = () => stored(SAMPLE.bookings.sim)
const dinner = () => stored(SAMPLE.bookings.dinner)

/** Another member saves the booking first. */
function theySave(patch: Partial<Booking>, id: string = SAMPLE.bookings.sim) {
  db.bookings = db.bookings.map((b) =>
    b.id === id ? { ...b, ...patch, version: b.version + 1, updated_by_member_id: SAMPLE.members.he } : b,
  )
}

async function openBooking() {
  const { user, router } = renderApp(routes.bookings(SAMPLE.bookId))
  const open = async (title = SIM) => {
    await user.click(await screen.findByRole('button', { name: `改「${title}」` }))
    const sheet = within(await screen.findByRole('dialog', { name: '改预订项' }))
    const box = (label: string) => sheet.getByLabelText(label)
    const write = async (label: string, text: string) => {
      await user.clear(box(label))
      if (text) await user.type(box(label), text)
    }
    const press = async (name: string) => user.click(await sheet.findByRole('button', { name }))
    return { sheet, box, write, press }
  }
  /** Answer the conflict shown on the row. */
  const choose = async (title: string, name: string) => {
    const alert = await waitFor(() => within(row(title)).getByRole('alert'))
    await user.click(within(alert).getByRole('button', { name }))
  }
  return { user, router, open, choose, ...(await open()) }
}

const closed = () => waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

/** Back in the tab after a minute: the list is read again behind the sheet. */
async function readAgain(shown: string) {
  vi.spyOn(Date, 'now').mockReturnValue(Date.now() + 60_000)
  focusManager.setFocused(false)
  focusManager.setFocused(true)
  await within(row(SIM)).findByText(shown)
}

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

afterEach(() => {
  server.events.removeAllListeners()
  focusManager.setFocused(undefined)
})

describe('EditBookingSheet — their version is read again behind the sheet', () => {
  it('asks, and keeps their note when I only changed the title', async () => {
    const { choose, write, press } = await openBooking()
    await write(TITLE, '办两张电话卡')
    theySave({ note: '机场柜台' })
    await readAgain('机场柜台')
    await press('保存')
    await closed()
    await choose(SIM, '还是用我的')
    await waitFor(() => expect(sim().title).toBe('办两张电话卡'))
    expect(sim().note).toBe('机场柜台')
  })

  it('asks before mine replaces theirs in the same field', async () => {
    const { write, press } = await openBooking()
    await write(NOTE, '提前买')
    theySave({ note: '机场柜台' })
    await readAgain('机场柜台')
    await press('保存')
    await closed()
    expect(await within(row(SIM)).findByRole('alert')).toHaveTextContent('小禾刚改过这条')
    expect(sim().note).toBe('机场柜台')
  })

  it('does not ask when only its files changed', async () => {
    const { write, press } = await openBooking()
    await write(TITLE, '办两张电话卡')
    theySave({ attachment_ids: [] })
    vi.spyOn(Date, 'now').mockReturnValue(Date.now() + 60_000)
    const { answered, release } = holdResponse('GET')
    focusManager.setFocused(false)
    focusManager.setFocused(true)
    await answered
    await release()
    await press('保存')
    await waitFor(() => expect(sim().title).toBe('办两张电话卡'))
  })
})

describe('EditBookingSheet — 还是用我的 and 用对方的', () => {
  it('on the same field, mine wins with 还是用我的 and theirs with 用对方的', async () => {
    const { open, choose, write, press } = await openBooking()
    theySave({ note: '机场柜台' })
    await write(NOTE, '提前买')
    await press('保存')
    await closed()
    await choose(SIM, '用对方的')
    const again = await open()
    expect(again.box(NOTE)).toHaveValue('机场柜台')
    theySave({ note: '车站柜台' })
    await again.write(NOTE, '提前买')
    await again.press('保存')
    await closed()
    await choose(SIM, '还是用我的')
    await waitFor(() => expect(sim().note).toBe('提前买'))
  })

  it('keeps both of their changes through a second conflict', async () => {
    const { choose, write, press } = await openBooking()
    theySave({ note: '机场柜台' })
    await write(TITLE, '办两张电话卡')
    await press('保存')
    await closed()
    await within(row(SIM)).findByRole('alert')
    theySave({ note: '车站柜台', assignee_member_id: SAMPLE.members.tuan })
    await choose(SIM, '还是用我的')
    await waitFor(() => expect(within(row(SIM)).getByRole('alert')).toHaveTextContent('车站柜台'))
    await choose(SIM, '还是用我的')
    await waitFor(() => expect(sim().title).toBe('办两张电话卡'))
    expect(sim()).toMatchObject({ note: '车站柜台', assignee_member_id: SAMPLE.members.tuan })
  })

  it('clearing a field is a change; nothing changed sends nothing', async () => {
    theySave({ note: '机场柜台' })
    const sent = recordPatches()
    const { open, press } = await openBooking()
    await press('保存')
    await closed()
    expect(sent).toEqual([])
    const again = await open()
    await again.write(NOTE, '')
    await again.press('保存')
    await closed()
    expect(sent).toEqual([{ note: null }])
  })
})

describe('EditBookingSheet — an answer that comes when another sheet is open', () => {
  it('a success does not close it', async () => {
    const { open, write, press } = await openBooking()
    await write(NOTE, '提前买')
    const { answered, release } = holdResponse('PATCH')
    await press('保存')
    expect(await answered).toBe(200)
    await press('关闭面板')
    const other = await open(DINNER)
    await other.write(NOTE, '靠窗')
    await release()
    expect(other.box(NOTE)).toBeInTheDocument()
    expect(other.box(NOTE)).toHaveValue('靠窗')
    expect(screen.getByText('已保存')).toBeInTheDocument()
  })

  it('a conflict does not close it, and still waits on its own row after the other was saved', async () => {
    const { open, choose, write, press } = await openBooking()
    theySave({ note: '机场柜台' })
    await write(TITLE, '办两张电话卡')
    const { answered, release } = holdResponse('PATCH')
    await press('保存')
    expect(await answered).toBe(409)
    await press('关闭面板')
    const other = await open(DINNER)
    await other.write(NOTE, '靠窗')
    await release()
    expect(other.box(NOTE)).toBeInTheDocument()
    expect(other.box(NOTE)).toHaveValue('靠窗')
    await other.press('保存')
    await closed()
    expect(dinner().note).toBe('靠窗')
    await choose(SIM, '还是用我的')
    await waitFor(() => expect(sim()).toMatchObject({ title: '办两张电话卡', note: '机场柜台' }))
  })

  it('keeps two conflicts apart, each on its own row', async () => {
    const { open, choose, write, press } = await openBooking()
    theySave({ note: '机场柜台' })
    theySave({ note: '两个大人' }, SAMPLE.bookings.dinner)
    await write(TITLE, '办两张电话卡')
    await press('保存')
    await closed()
    await within(row(SIM)).findByRole('alert')
    const other = await open(DINNER)
    await other.write(TITLE, '河边食堂靠窗位')
    await other.press('保存')
    await closed()
    await choose(DINNER, '还是用我的')
    await waitFor(() => expect(dinner()).toMatchObject({ title: '河边食堂靠窗位', note: '两个大人' }))
    await choose(SIM, '还是用我的')
    await waitFor(() => expect(sim()).toMatchObject({ title: '办两张电话卡', note: '机场柜台' }))
  })

  it('a new booking that arrives late does not close it', async () => {
    const { user, open, press } = await openBooking()
    await press('关闭面板')
    await user.click(screen.getByRole('button', { name: '加一项' }))
    const adding = within(await screen.findByRole('dialog', { name: '加一项预订' }))
    await user.type(adding.getByLabelText(TITLE), '填入境申报')
    const { answered, release } = holdResponse('POST')
    await user.click(adding.getByRole('button', { name: '加上' }))
    expect(await answered).toBe(201)
    await user.click(adding.getByRole('button', { name: '关闭面板' }))
    const other = await open(DINNER)
    await other.write(NOTE, '靠窗')
    await release()
    expect(await screen.findByText('填入境申报')).toBeInTheDocument()
    expect(other.box(NOTE)).toBeInTheDocument()
    expect(other.box(NOTE)).toHaveValue('靠窗')
  })
})

describe('EditBookingSheet — left or opened again before the answer came', () => {
  it('says so when the conflict comes after I left the page', async () => {
    const { router, write, press } = await openBooking()
    theySave({ note: '机场柜台' })
    await write(TITLE, '办两张电话卡')
    const { answered, release } = holdResponse('PATCH')
    await press('保存')
    expect(await answered).toBe(409)
    await act(() => router.navigate(routes.day(SAMPLE.bookId, db.books[0]?.start_date ?? '')))
    await closed()
    await release()
    expect(screen.getByText(LATE)).toBeInTheDocument()
  })

  it('keeps both of my changes when I change another field of the same booking', async () => {
    const { open, choose, write, press } = await openBooking()
    await write(TITLE, '办两张电话卡')
    const { answered, release } = holdResponse('PATCH')
    await press('保存')
    expect(await answered).toBe(200)
    await press('关闭面板')
    const again = await open()
    await again.write(NOTE, '提前买')
    await release()
    expect(again.box(NOTE)).toBeInTheDocument()
    expect(again.box(NOTE)).toHaveValue('提前买')
    await again.press('保存')
    await closed()
    expect(await within(row('办两张电话卡')).findByRole('alert')).toHaveTextContent('你刚改过这条')
    await choose('办两张电话卡', '还是用我的')
    await waitFor(() => expect(sim()).toMatchObject({ title: '办两张电话卡', note: '提前买' }))
  })
})

describe('EditBookingSheet — saved again while an earlier change still waits for a choice', () => {
  const MINE = '办两张电话卡'
  const alertOn = (title: string) => within(row(title)).findByRole('alert')

  /** My title was refused because they changed `patch` first; the choice waits on the row. */
  async function waiting(patch: Partial<Booking>) {
    const app = await openBooking()
    theySave(patch)
    await app.write(TITLE, MINE)
    await app.press('保存')
    await closed()
    await alertOn(SIM)
    return app
  }

  it('the refusal comes while I type in the same booking: says so, and keeps both', async () => {
    const { open, choose, write, press } = await openBooking()
    theySave({ due_date: '2030-01-01' })
    await write(TITLE, MINE)
    const { answered, release } = holdResponse('PATCH')
    await press('保存')
    expect(await answered).toBe(409)
    await press('关闭面板')
    const again = await open()
    await again.write(NOTE, '提前买')
    await release()
    expect(screen.getByText(LATE)).toBeInTheDocument()
    expect(again.box(NOTE)).toHaveValue('提前买')
    await again.press('保存')
    await closed()
    await alertOn(SIM)
    expect(sim()).toMatchObject({ title: SIM, note: null })
    await choose(SIM, '还是用我的')
    await waitFor(() => expect(sim()).toMatchObject({ title: MINE, note: '提前买', due_date: '2030-01-01' }))
    await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument())
  })

  it.each([false, true])('keeps the waiting title through a second save (list read again: %s)', async (again) => {
    const { open, choose } = await waiting({ note: '机场柜台' })
    if (again) await readAgain('机场柜台')
    const second = await open()
    await second.write(NOTE, '提前买')
    await second.press('保存')
    await closed()
    await alertOn(SIM)
    await choose(SIM, '还是用我的')
    await waitFor(() => expect(sim()).toMatchObject({ title: MINE, note: '提前买' }))
    await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument())
  })

  it.each([
    ['还是用我的', MINE],
    ['用对方的', '办当地电话卡'],
  ])('never sends my title before I choose when they changed it too: %s', async (choice, title) => {
    const { open, choose } = await waiting({ title: '办当地电话卡', note: '机场柜台' })
    vi.spyOn(Date, 'now').mockReturnValue(Date.now() + 60_000)
    focusManager.setFocused(false)
    focusManager.setFocused(true)
    const sent = recordPatches()
    const second = await screen.findByText('办当地电话卡').then(() => open('办当地电话卡'))
    await second.write(NOTE, '提前买')
    await second.press('保存')
    await closed()
    await waitFor(() => expect(sim().note).toBe('提前买'))
    expect(sent).toEqual([{ note: '提前买' }])
    const alert = await alertOn('办当地电话卡')
    expect(alert).toHaveTextContent('小禾刚改过这条')
    await choose('办当地电话卡', choice)
    await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument())
    expect(sim()).toMatchObject({ title, note: '提前买' })
    expect(within(row(title)).getByText('提前买')).toBeInTheDocument()
  })

  it('用对方的 after both were refused shows what is stored', async () => {
    const { open, choose } = await waiting({ title: '办当地电话卡', note: '机场柜台' })
    const second = await open()
    await second.write(NOTE, '提前买')
    await second.press('保存')
    await closed()
    await alertOn(SIM)
    await choose(SIM, '用对方的')
    expect(await screen.findByText('办当地电话卡')).toBeInTheDocument()
    expect(within(row('办当地电话卡')).getByText('机场柜台')).toBeInTheDocument()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(sim()).toMatchObject({ title: '办当地电话卡', note: '机场柜台', version: 2 })
  })

  it('a later title that was saved is not replaced by the waiting one', async () => {
    const { open } = await waiting({ note: '机场柜台' })
    await readAgain('机场柜台')
    const second = await open()
    await second.write(TITLE, '办三张电话卡')
    await second.press('保存')
    await closed()
    await waitFor(() => expect(sim().title).toBe('办三张电话卡'))
    await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument())
  })

  it('keeps the waiting title when I then drop the booking', async () => {
    const { open, choose } = await waiting({ note: '机场柜台' })
    const second = await open()
    await second.press('不用了')
    await closed()
    await choose(SIM, '还是标为不用了')
    await waitFor(() => expect(sim().status).toBe('dropped'))
    await choose(SIM, '还是用我的')
    await waitFor(() => expect(sim()).toMatchObject({ title: MINE, status: 'dropped', note: '机场柜台' }))
  })

  it('还是用我的 that does not get through can be tried again', async () => {
    const { choose } = await waiting({ note: '机场柜台' })
    server.use(http.patch(api('/books/:bookId/bookings/:bookingId'), () => HttpResponse.error(), { once: true }))
    await choose(SIM, '还是用我的')
    await waitFor(() => expect(within(row(SIM)).getByRole('button', { name: '还是用我的' })).toBeEnabled())
    await choose(SIM, '还是用我的')
    await waitFor(() => expect(sim().title).toBe(MINE))
  })
})
