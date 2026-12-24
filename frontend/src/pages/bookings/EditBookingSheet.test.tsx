import { focusManager } from '@tanstack/react-query'
import { act, screen, waitFor, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Booking } from '@/api/types'
import { routes } from '@/app/paths'
import { bumped, commit, db, takeFromTrash } from '@/mocks/db'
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

describe('EditBookingSheet — only the amount saved again while my 标为已订 waits', () => {
  const yen = (amount: number) => ({ amount, currency: 'JPY' })

  /** I marked it booked (200, MINE-1), they had already (900); then I only correct the amount to 300. */
  async function corrected(record: boolean, theirs: Partial<Booking> = {}) {
    Object.assign(sim(), { assignee_member_id: SAMPLE.members.me })
    const { user } = renderApp(routes.bookings(SAMPLE.bookId))
    await screen.findByText(SIM)
    await user.click(within(row(SIM)).getByRole('button', { name: '标为已订' }))
    const mark = within(await screen.findByRole('dialog'))
    await user.type(mark.getByLabelText('实付金额'), '200')
    await user.type(mark.getByLabelText('确认号'), 'MINE-1')
    if (record) await user.click(mark.getByRole('switch', { name: '记到账本' }))
    theySave({ status: 'booked', paid: yen(900), ...theirs })
    await user.click(mark.getByRole('button', { name: '标为已订' }))
    await closed()
    await within(row(SIM)).findByRole('alert')
    await readAgain('实付 JP¥900')
    await user.click(screen.getByRole('button', { name: `改「${SIM}」` }))
    const edit = within(await screen.findByRole('dialog', { name: '改预订项' }))
    await user.clear(edit.getByLabelText('实付金额'))
    await user.type(edit.getByLabelText('实付金额'), '300')
    await user.click(edit.getByRole('button', { name: '保存' }))
    await closed()
    await waitFor(() => expect(sim().paid).toEqual(yen(300)))
    const recorded = db.expenses.length
    await user.click(within(await within(row(SIM)).findByRole('alert')).getByRole('button', { name: '还是标为已订' }))
    await waitFor(() => expect(sim().confirmation_no).toBe('MINE-1'))
    await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument())
    return db.expenses.slice(recorded)
  }

  it('keeps the confirmation number, and the amount I saved last', async () => {
    expect(await corrected(false)).toEqual([])
    expect(sim()).toMatchObject({ status: 'booked', paid: yen(300) })
  })

  it('记到账本 records once, the amount I saved last', async () => {
    expect(await corrected(true)).toMatchObject([{ booking_id: sim().id, amount: yen(300) }])
    expect(sim().paid).toEqual(yen(300))
  })

  it('记到账本 does not record a second time when they had recorded it', async () => {
    const theirs = db.expenses[0]?.id
    expect(theirs).toBeDefined()
    expect(await corrected(true, { expense_id: theirs })).toEqual([])
    expect(sim().expense_id).toBe(theirs)
  })
})

describe('标为已订 sent again while the first waits — 记到账本 is as I left it the last time', () => {
  it.each([
    { first: true, last: false, saved: false },
    { first: true, last: false, saved: true },
    { first: false, last: true, saved: false },
    { first: false, last: true, saved: true },
  ])('on at first: $first, the last time: $last (the second one saved: $saved)', async ({ first, last, saved }) => {
    Object.assign(sim(), { assignee_member_id: SAMPLE.members.me })
    const before = db.expenses.length
    const { user } = renderApp(routes.bookings(SAMPLE.bookId))
    await screen.findByText(SIM)
    const mark = async (amount: string, record: boolean, confirmation?: string) => {
      await user.click(within(row(SIM)).getByRole('button', { name: '标为已订' }))
      const sheet = within(await screen.findByRole('dialog', { name: `标为已订：${SIM}` }))
      await user.type(sheet.getByLabelText('实付金额'), amount)
      if (confirmation) await user.type(sheet.getByLabelText('确认号'), confirmation)
      if (record) await user.click(sheet.getByRole('switch', { name: '记到账本' }))
      if (confirmation) theySave({ note: '机场柜台' })
      await user.click(sheet.getByRole('button', { name: '标为已订' }))
      await waitFor(() => expect(screen.queryByRole('dialog', { name: `标为已订：${SIM}` })).not.toBeInTheDocument())
    }
    await mark('200', first, 'MINE-1')
    await within(row(SIM)).findByRole('alert')
    if (saved) await readAgain('机场柜台')
    await mark('300', last)
    // Recorded right away, it is opened to check the split.
    if (saved && last)
      await user.click(
        within(await screen.findByRole('dialog', { name: '改这笔账' })).getByRole('button', { name: '关闭面板' }),
      )
    await user.click(within(await within(row(SIM)).findByRole('alert')).getByRole('button', { name: '还是标为已订' }))
    await waitFor(() => expect(sim().confirmation_no).toBe('MINE-1'))
    await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument())
    expect(sim()).toMatchObject({ status: 'booked', paid: { amount: 300 }, note: '机场柜台' })
    expect(db.expenses.slice(before).map((e) => [e.booking_id, e.amount.amount])).toEqual(last ? [[sim().id, 300]] : [])
  })
})

/** The writes sent from now on, as `METHOD last-part-of-path`. */
function recordWrites(): string[] {
  const sent: string[] = []
  server.events.on('request:start', ({ request }) => {
    if (request.method !== 'GET') sent.push(`${request.method} ${new URL(request.url).pathname.split('/').at(-1)}`)
  })
  return sent
}

/** Back in the tab after a minute, once the list was read again (whether or not the row looks different). */
async function rereadBehindSheet() {
  vi.spyOn(Date, 'now').mockReturnValue(Date.now() + 60_000)
  let read = false
  server.events.on('response:mocked', ({ request }) => {
    if (request.url.includes('/bookings')) read = true
  })
  focusManager.setFocused(false)
  focusManager.setFocused(true)
  await waitFor(() => expect(read).toBe(true))
  await act(() => new Promise((resolve) => setTimeout(resolve, 50)))
}

describe('标为已订 — they changed it while my sheet was open', () => {
  const yen = (amount: number) => ({ amount, currency: 'JPY' })
  const theirBooked: Partial<Booking> = { status: 'booked', paid: yen(900) }

  /** My sheet for SIM, filled in with 200 and maybe more, and not submitted yet. */
  async function marking({ confirmation = '', record = false } = {}) {
    Object.assign(sim(), { assignee_member_id: SAMPLE.members.me })
    const { user, router } = renderApp(routes.bookings(SAMPLE.bookId))
    await screen.findByText(SIM)
    await user.click(within(row(SIM)).getByRole('button', { name: '标为已订' }))
    const sheet = within(await screen.findByRole('dialog', { name: `标为已订：${SIM}` }))
    await user.type(sheet.getByLabelText('实付金额'), '200')
    if (confirmation) await user.type(sheet.getByLabelText('确认号'), confirmation)
    if (record) await user.click(sheet.getByRole('switch', { name: '记到账本' }))
    const submit = () => user.click(sheet.getByRole('button', { name: '标为已订' }))
    const alert = () => within(row(SIM)).findByRole('alert')
    const choose = async (name: string) => {
      await user.click(within(await alert()).getByRole('button', { name }))
      await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument())
    }
    return { user, router, sheet, submit, alert, choose }
  }

  describe.each([true, false])('list read again behind the sheet: %s', (again) => {
    const theyChange = async (patch: Partial<Booking>) => {
      theySave(patch)
      if (again) await rereadBehindSheet()
    }

    it('asks before my amount replaces theirs, and shows theirs', async () => {
      const { submit, alert } = await marking()
      await theyChange(theirBooked)
      await submit()
      await closed()
      expect(await alert()).toHaveTextContent('小禾刚改过这条')
      expect(await alert()).toHaveTextContent('实付 JP¥900')
      expect(sim()).toMatchObject({ ...theirBooked, version: 2 })
    })

    it('用对方的 keeps theirs and writes nothing', async () => {
      const { submit, choose } = await marking({ confirmation: 'MINE-1' })
      await theyChange(theirBooked)
      await submit()
      await closed()
      const sent = recordWrites()
      await choose('用对方的')
      expect(within(row(SIM)).getByText('实付 JP¥900')).toBeInTheDocument()
      expect(sent).toEqual([])
      expect(sim()).toMatchObject({ ...theirBooked, confirmation_no: null, version: 2 })
    })

    it('还是标为已订 saves my amount and keeps what only they filled in', async () => {
      const { submit, choose } = await marking()
      const others = { confirmation_no: 'THEIRS-1', note: '机场柜台', due_date: '2030-01-01' }
      await theyChange({ ...theirBooked, ...others })
      await submit()
      await closed()
      await choose('还是标为已订')
      expect(sim()).toMatchObject({ status: 'booked', paid: yen(200), ...others })
    })

    it.each([
      ['with their 标为已订', theirBooked],
      ['and nothing else', {}],
    ])('记到账本 does not record a second time when they recorded it %s', async (_, theirs) => {
      const expense = db.expenses[0]?.id
      expect(expense).toBeDefined()
      const before = db.expenses.length
      const { submit, choose } = await marking({ record: true })
      await theyChange({ ...theirs, expense_id: expense })
      await submit()
      await closed()
      await choose('还是标为已订')
      expect(sim()).toMatchObject({ status: 'booked', paid: yen(200), expense_id: expense })
      expect(db.expenses).toHaveLength(before)
    })

    it('says so when the conflict comes after I left the page', async () => {
      const { router, submit } = await marking()
      await theyChange(theirBooked)
      const { answered, release } = holdResponse('POST')
      await submit()
      expect(await answered).toBe(409)
      await act(() => router.navigate(routes.day(SAMPLE.bookId, db.books[0]?.start_date ?? '')))
      await closed()
      await release()
      expect(screen.getByText(LATE)).toBeInTheDocument()
      expect(sim().paid).toEqual(yen(900))
    })

    it('asks on the row when the conflict comes after I closed the sheet', async () => {
      const { user, sheet, submit, alert } = await marking()
      await theyChange(theirBooked)
      const { answered, release } = holdResponse('POST')
      await submit()
      expect(await answered).toBe(409)
      await user.click(sheet.getByRole('button', { name: '关闭面板' }))
      await closed()
      await release()
      expect(await alert()).toHaveTextContent('小禾刚改过这条')
      expect(sim().paid).toEqual(yen(900))
    })
  })

  it('does not ask when only its files changed', async () => {
    const { submit } = await marking()
    theySave({ attachment_ids: [] })
    await rereadBehindSheet()
    await submit()
    await waitFor(() => expect(sim()).toMatchObject({ status: 'booked', paid: yen(200) }))
    await closed()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })
})

describe('删除, then 撤回, while an earlier change still waits for a choice', () => {
  const MINE = '办两张电话卡'

  /** My title waits on the row, the list was read again; then I deleted the booking. */
  async function deleted() {
    const app = await openBooking()
    await app.write(TITLE, MINE)
    theySave({ note: '机场柜台' })
    await app.press('保存')
    await closed()
    await within(row(SIM)).findByRole('alert')
    await readAgain('机场柜台')
    const again = await app.open()
    await again.press('删除')
    await closed()
    await waitFor(() => expect(screen.queryByText(SIM)).not.toBeInTheDocument())
    const undo = async () => app.user.click(await screen.findByRole('button', { name: '撤回' }))
    return { ...app, undo }
  }

  it.each([
    ['还是用我的', MINE],
    ['用对方的', SIM],
  ])('it waits on the row again, is not sent by itself, and one choice settles it: %s', async (choice, title) => {
    const { undo, choose } = await deleted()
    const sent = recordWrites()
    await undo()
    await screen.findByText('已撤回')
    expect(await within(row(SIM)).findByRole('alert')).toHaveTextContent('小禾刚改过这条')
    expect(sent).toEqual(['POST revert'])
    expect(sim()).toMatchObject({ title: SIM, note: '机场柜台' })
    await choose(SIM, choice)
    await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument())
    expect(sim()).toMatchObject({ title, note: '机场柜台' })
    expect(sent).toHaveLength(choice === '用对方的' ? 1 : 2)
  })

  it('asks about what they changed right after the 撤回', async () => {
    const { undo, choose } = await deleted()
    await undo()
    await screen.findByText('已撤回')
    await within(row(SIM)).findByRole('alert')
    theySave({ title: '办当地电话卡' })
    await choose(SIM, '还是用我的')
    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('办当地电话卡'))
    expect(sim().title).toBe('办当地电话卡')
  })

  it('my 标为已订 waits again too, and records once', async () => {
    Object.assign(sim(), { assignee_member_id: SAMPLE.members.me })
    const before = db.expenses.length
    const { user } = renderApp(routes.bookings(SAMPLE.bookId))
    await screen.findByText(SIM)
    await user.click(within(row(SIM)).getByRole('button', { name: '标为已订' }))
    const mark = within(await screen.findByRole('dialog'))
    await user.type(mark.getByLabelText('实付金额'), '200')
    await user.type(mark.getByLabelText('确认号'), 'MINE-1')
    await user.click(mark.getByRole('switch', { name: '记到账本' }))
    theySave({ note: '机场柜台' })
    await user.click(mark.getByRole('button', { name: '标为已订' }))
    await closed()
    await readAgain('机场柜台')
    await user.click(screen.getByRole('button', { name: `改「${SIM}」` }))
    await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '删除' }))
    await closed()
    await user.click(await screen.findByRole('button', { name: '撤回' }))
    await screen.findByText('已撤回')
    const alert = await within(row(SIM)).findByRole('alert')
    expect(sim()).toMatchObject({ status: 'todo', paid: null })
    await user.click(within(alert).getByRole('button', { name: '还是标为已订' }))
    await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument())
    expect(sim()).toMatchObject({ status: 'booked', paid: { amount: 200 }, confirmation_no: 'MINE-1' })
    expect(db.expenses.slice(before)).toMatchObject([{ booking_id: sim().id, amount: { amount: 200 } }])
  })

  it('says it was not saved when I left the page before the 撤回', async () => {
    const { router, undo } = await deleted()
    await act(() => router.navigate(routes.day(SAMPLE.bookId, db.books[0]?.start_date ?? '')))
    await undo()
    expect(await screen.findByText('已撤回。之前等着选的改动没有保存。')).toBeInTheDocument()
    expect(sim().title).toBe(SIM)
  })
})

describe('what I did, and its 撤回, while an earlier change still waits — is the newest version only mine on top?', () => {
  const MINE = '办两张电话卡'
  const THEIRS = '买当地电话卡'
  const { me, he } = SAMPLE.members

  /** They change the title in a change set of their own, first taking the booking back from the trash when it is there. */
  function theyRename() {
    const trashed = db.trash.find((t) => t.value.id === SAMPLE.bookings.sim)?.value as Booking | undefined
    if (trashed) takeFromTrash('bookings', trashed.id)
    const before = trashed ? bumped(trashed, {}, he) : sim()
    const op = { collection: 'bookings', id: before.id, action: 'update', before } as const
    commit(before.book_id, [{ ...op, after: bumped(before, { title: THEIRS }, he) }], {
      actor: { member_id: he, via: 'web', ai_connection_id: null, client_name: null },
    })
  }

  /** My title waits on the row, the list was read again (maybe with their title by then); then I did `what`. */
  async function didThen(what: string, renamedFirst = false) {
    Object.assign(sim(), { assignee_member_id: me })
    const app = await openBooking()
    await app.write(TITLE, MINE)
    theySave({ note: '机场柜台' })
    await app.press('保存')
    await closed()
    await within(row(SIM)).findByRole('alert')
    await readAgain('机场柜台')
    if (renamedFirst) theyRename()
    if (renamedFirst) await rereadBehindSheet()
    const title = renamedFirst ? THEIRS : SIM
    if (what === '标为已订') {
      await app.user.click(within(row(title)).getByRole('button', { name: '标为已订' }))
      const sheet = within(await screen.findByRole('dialog', { name: `标为已订：${title}` }))
      await app.user.click(sheet.getByRole('button', { name: '标为已订' }))
    } else {
      const again = await app.open(title)
      if (what === '改备注') await again.write(NOTE, '提前买')
      await again.press(what === '改备注' ? '保存' : '删除')
    }
    await closed()
    const undo = async () => app.user.click(await screen.findByRole('button', { name: '撤回' }))
    const mine = async () =>
      app.user.click(within(await screen.findByRole('alert')).getByRole('button', { name: '还是用我的' }))
    /** My choice does not write over their title: I am asked about it, and can still have mine. */
    const asksAgain = async () => {
      expect(await screen.findByText(THEIRS)).toBeInTheDocument()
      await mine()
      await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent(THEIRS))
      expect(screen.getByRole('alert')).toHaveTextContent('小禾刚改过这条')
      expect(sim().title).toBe(THEIRS)
      await mine()
      await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument())
      expect(sim().title).toBe(MINE)
    }
    return { undo, mine, asksAgain }
  }

  it.each(['标为已订', '改备注', '标为已订、撤回', '删除、撤回'])(
    'they changed it before I did this, and I had not chosen: %s',
    async (what) => {
      const { undo, asksAgain } = await didThen(what.replace('、撤回', ''), true)
      if (what.endsWith('撤回')) await undo()
      if (what.endsWith('撤回')) await screen.findByText('已撤回')
      await asksAgain()
    },
  )

  describe.each(['标为已订', '删除'])('%s', (what) => {
    it('no: they changed it first, so nothing was taken back', async () => {
      const { undo, asksAgain } = await didThen(what)
      theyRename()
      await undo()
      expect(await screen.findByText('这期间有人又改过，没能撤回。')).toBeInTheDocument()
      await asksAgain()
    })

    it('no: they changed it after the 撤回, before the list was read again', async () => {
      const { undo, asksAgain } = await didThen(what)
      const { answered, release } = holdResponse('POST')
      await undo()
      expect(await answered).toBe(200)
      theyRename()
      await release()
      expect(await screen.findByText('已撤回')).toBeInTheDocument()
      await asksAgain()
    })

    it('yes: one choice settles it', async () => {
      const { undo, mine } = await didThen(what)
      await undo()
      expect(await screen.findByText('已撤回')).toBeInTheDocument()
      await mine()
      await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument())
      expect(sim()).toMatchObject({ title: MINE, status: 'todo', note: '机场柜台' })
    })
  })
})
