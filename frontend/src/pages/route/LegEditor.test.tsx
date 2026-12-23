import { focusManager } from '@tanstack/react-query'
import { act, screen, waitFor, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { deleteLeg, upsertLeg, type LegUpsert } from '@/api/legs'
import type { Leg } from '@/api/types'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { server } from '@/mocks/server'
import { holdResponse } from '@/test/holdResponse'
import { renderApp } from '@/test/render'
import { dbItem, tripDay } from '@/test/sampleData'

/** 第 3 天的巴士：35 分钟，每人 600 日元。 */
function stored(): Leg {
  const bus = db.legs.find((l) => l.date === tripDay(2) && l.mode === 'bus')
  if (!bus) throw new Error('no bus leg')
  return bus
}

async function openLeg() {
  const id = stored().id
  const leg = () => db.legs.find((l) => l.id === id) as Leg
  /** Another member saves the leg first. */
  const theySave = (patch: Partial<Leg>) => {
    db.legs = db.legs.map((l) =>
      l.id === id ? { ...l, ...patch, version: l.version + 1, updated_by_member_id: SAMPLE.members.he } : l,
    )
  }
  const title = (itemId: string | null) => db.items.find((i) => i.id === itemId)?.title ?? ''
  const ends = (l: Leg) => `${title(l.from_item_id)} → ${title(l.to_item_id)}`
  const { user, router } = renderApp(routes.route(SAMPLE.bookId, tripDay(2)))
  const open = async (l: Leg) => {
    await user.click(await screen.findByRole('button', { name: `改这一段：${ends(l)}` }))
    return within(await screen.findByRole('dialog', { name: '这一段怎么走' }))
  }
  const sheet = await open(leg())
  const box = (label: string) => sheet.getByRole('textbox', { name: label })
  const write = async (label: string, text: string) => {
    await user.clear(box(label))
    if (text) await user.type(box(label), text)
  }
  const press = async (label: string) => user.click(await sheet.findByRole('button', { name: label }))
  /** Another member deletes the leg, and the page reads the day again. */
  const theyDelete = async () => {
    const name = `加一段怎么走：${ends(leg())}`
    db.legs = db.legs.filter((l) => l.id !== id)
    readAgain()
    await screen.findByRole('button', { name, hidden: true })
    return name
  }
  return { user, router, leg, theySave, theyDelete, open, box, write, press, sheet }
}

const LATE = '刚才的改动没有保存，有人先改过。'
const COST = '多少钱（JPY）'
const MINUTES = '大约几分钟'
const yen = (amount: number) => ({ amount, currency: 'JPY' })

const closed = () => waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

/** Back in the tab after a minute: the day is read again behind the sheet. */
function readAgain() {
  vi.spyOn(Date, 'now').mockReturnValue(Date.now() + 60_000)
  focusManager.setFocused(false)
  focusManager.setFocused(true)
}

/** The bodies of the PUTs sent from now on. */
function recordPuts(): unknown[] {
  const sent: unknown[] = []
  server.events.on('request:start', ({ request }) => {
    if (request.method === 'PUT')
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

describe('LegEditor — 还是用我的 keeps what I did not touch', () => {
  it('keeps their cost when I only changed the minutes', async () => {
    const { leg, theySave, write, press } = await openLeg()
    theySave({ cost: yen(800) })
    await write(MINUTES, '40')
    await press('保存')
    await press('还是用我的')
    await closed()
    expect(leg()).toMatchObject({ minutes: 40, cost: yen(800), cost_per_person: true })
  })

  it('keeps their mode, line and note when I only changed the cost', async () => {
    const { leg, theySave, write, press } = await openLeg()
    theySave({ mode: 'tram', line: '河岸线', note: '坐到终点' })
    await write(COST, '700')
    await press('保存')
    await press('还是用我的')
    await closed()
    expect(leg()).toMatchObject({ mode: 'tram', line: '河岸线', note: '坐到终点', cost: yen(700) })
  })

  it('treats the cost and 每人 / 合计 as one thing, so an amount never changes meaning', async () => {
    const { leg, theySave, write, press } = await openLeg()
    theySave({ cost: yen(2400), cost_per_person: false })
    await write(COST, '700')
    await press('保存')
    await press('还是用我的')
    await closed()
    expect(leg()).toMatchObject({ cost: yen(700), cost_per_person: true })
  })

  it('keeps both of their changes through a second conflict', async () => {
    const { leg, theySave, write, press, sheet } = await openLeg()
    theySave({ cost: yen(800) })
    await write(MINUTES, '40')
    await press('保存')
    await sheet.findByRole('alert')
    theySave({ mode: 'tram', cost: yen(900) })
    await press('还是用我的')
    await waitFor(() => expect(sheet.getByRole('alert')).toHaveTextContent('有轨电车'))
    await press('还是用我的')
    await closed()
    expect(leg()).toMatchObject({ mode: 'tram', minutes: 40, cost: yen(900) })
  })

  it('on the same field, mine wins with 还是用我的 and theirs with 用对方的', async () => {
    const { leg, theySave, box, write, press } = await openLeg()
    theySave({ minutes: 50 })
    await write(MINUTES, '40')
    await press('保存')
    await press('用对方的')
    expect(box(MINUTES)).toHaveValue('50')
    theySave({ minutes: 55 })
    await write(MINUTES, '40')
    await press('保存')
    await press('还是用我的')
    await closed()
    expect(leg().minutes).toBe(40)
  })

  it('sends what I typed after the conflict appeared', async () => {
    const { leg, theySave, write, press, sheet } = await openLeg()
    theySave({ cost: yen(800) })
    await write(MINUTES, '40')
    await press('保存')
    await sheet.findByRole('alert')
    await write(MINUTES, '45')
    await write('备注', '走东口')
    await press('还是用我的')
    await closed()
    expect(leg()).toMatchObject({ minutes: 45, note: '走东口', cost: yen(800) })
  })

  it('still asks when their version arrives while I type', async () => {
    const { leg, theySave, write, press } = await openLeg()
    await write(MINUTES, '40')
    theySave({ mode: 'tram', cost: yen(800) })
    readAgain()
    await screen.findByText(/^有轨电车 · 约 35 分钟/)
    await press('保存')
    await press('还是用我的')
    await closed()
    expect(leg()).toMatchObject({ mode: 'tram', minutes: 40, cost: yen(800) })
  })
})

describe('LegEditor — sends only what changed', () => {
  it('clearing a field is a change; the others are not sent', async () => {
    const sent = recordPuts()
    const { leg, write, press } = await openLeg()
    const { id, date, from_item_id, to_item_id } = leg()
    await write('备注', '')
    await press('保存')
    await closed()
    expect(sent).toEqual([{ leg_id: id, date, from_item_id, to_item_id, mode: 'bus', note: null }])
    expect(leg()).toMatchObject({ note: null, minutes: 35, cost: yen(600), cost_per_person: true })
  })

  it('sends nothing when nothing changed', async () => {
    const sent = recordPuts()
    const { press } = await openLeg()
    await press('保存')
    await closed()
    expect(screen.getByText('没有改动')).toBeInTheDocument()
    expect(sent).toEqual([])
  })
})

describe('LegEditor — 还是用我的 after taking back all of my changes', () => {
  it('sends nothing, and opening it again shows what is stored now', async () => {
    const sent = recordPuts()
    const { leg, theySave, open, write, press, sheet } = await openLeg()
    theySave({ minutes: 24 })
    await write(COST, '700')
    await press('保存')
    await sheet.findByRole('alert')
    await write(COST, '600')
    sent.length = 0
    await press('还是用我的')
    await closed()
    expect(sent).toEqual([])
    const again = await open(leg())
    expect(again.getByRole('textbox', { name: MINUTES })).toHaveValue('24')
  })

  it('does not put an older version over one that was read since', async () => {
    const { leg, theySave, open, write, press, sheet } = await openLeg()
    theySave({ minutes: 24 })
    await write(COST, '700')
    await press('保存')
    await sheet.findByRole('alert')
    theySave({ minutes: 28 })
    readAgain()
    await screen.findByText(/^巴士 · 约 28 分钟/)
    await write(COST, '600')
    await press('还是用我的')
    await closed()
    const again = await open(leg())
    expect(again.getByRole('textbox', { name: MINUTES })).toHaveValue('28')
  })
})

describe('LegEditor — an answer that comes after the sheet was closed', () => {
  const taxi = () => db.legs.find((l) => l.date === tripDay(2) && l.mode === 'taxi')

  it.each([
    ['保存', 'PUT'],
    ['删掉这一段', 'DELETE'],
  ])(
    'a conflict from %s on one leg does not reach another: 删掉这一段 deletes the one shown',
    async (button, method) => {
      const { user, leg, theySave, open, write, press } = await openLeg()
      const other = taxi() as Leg
      theySave({ minutes: 24 })
      await write('备注', '走东口')
      const { answered, release } = holdResponse(method)
      await press(button)
      expect(await answered).toBe(409)
      await press('关闭面板')
      const sheet = await open(other)
      await release()
      expect(sheet.queryByRole('alert')).not.toBeInTheDocument()
      expect(screen.getByText(LATE)).toBeInTheDocument()
      await user.click(sheet.getByRole('button', { name: '删掉这一段' }))
      await closed()
      expect(taxi()).toBeUndefined()
      expect(leg()).toMatchObject({ minutes: 24, version: 2 })
      // The leg that was not saved now shows what is stored.
      const again = await open(leg())
      expect(again.getByRole('textbox', { name: MINUTES })).toHaveValue('24')
    },
  )

  it('a success does not close the leg opened since, which can be saved meanwhile', async () => {
    const { user, leg, open, write, press } = await openLeg()
    await write(MINUTES, '40')
    const { answered, release } = holdResponse('PUT')
    await press('保存')
    expect(await answered).toBe(200)
    await press('关闭面板')
    const sheet = await open(taxi() as Leg)
    const save = sheet.getByRole('button', { name: '保存' })
    expect(save).toBeEnabled()
    await user.type(sheet.getByRole('textbox', { name: '备注' }), '叫车')
    await release()
    expect(sheet.getByRole('textbox', { name: '备注' })).toHaveValue('叫车')
    expect(screen.getByText('已保存')).toBeInTheDocument()
    await user.click(save)
    await closed()
    expect(taxi()?.note).toBe('叫车')
    expect(leg().minutes).toBe(40)
  })

  it('says so when the first one fails after the second was saved', async () => {
    const { user, leg, theySave, open, write, press } = await openLeg()
    theySave({ minutes: 24 })
    await write('备注', '走东口')
    const { answered, release } = holdResponse('PUT')
    await press('保存')
    expect(await answered).toBe(409)
    await press('关闭面板')
    const sheet = await open(taxi() as Leg)
    await user.type(sheet.getByRole('textbox', { name: '备注' }), '叫车')
    await user.click(sheet.getByRole('button', { name: '保存' }))
    await closed()
    expect(taxi()?.note).toBe('叫车')
    await release()
    expect(await screen.findByText(LATE)).toBeInTheDocument()
    expect(leg().version).toBe(2)
  })
})

describe('LegEditor — the same leg deleted and added again by someone else', () => {
  it.each([
    ['用对方的', 24],
    ['还是用我的', 19],
  ])('%s: opening it again shows what is stored, once', async (pick, minutes) => {
    const { leg, open, box, write, press } = await openLeg()
    const old = leg()
    const { date, from_item_id, to_item_id } = old
    const ends = { date, from_item_id, to_item_id }
    await write(MINUTES, '19')
    await deleteLeg(SAMPLE.bookId, old)
    const { leg: next } = await upsertLeg(SAMPLE.bookId, { ...ends, mode: 'tram', minutes: 24, note: '北口' }, null)
    expect(next).toMatchObject({ version: old.version })
    expect(next.id).not.toBe(old.id)
    await press('保存')
    await press(pick)
    if (pick === '用对方的') {
      expect(box(MINUTES)).toHaveValue('24')
      await press('关闭面板')
    }
    await closed()
    const again = await open(next)
    expect(again.getByRole('textbox', { name: MINUTES })).toHaveValue(String(minutes))
    expect(again.getByRole('textbox', { name: '备注' })).toHaveValue('北口')
    const same = db.legs.filter((l) => l.from_item_id === from_item_id && l.to_item_id === to_item_id)
    expect(same).toEqual([expect.objectContaining({ id: next.id, mode: 'tram', minutes, note: '北口' })])
  })
})

/** 第 1 天的最后一段还没写。 */
async function openNewLeg() {
  const { user } = renderApp(routes.route(SAMPLE.bookId, tripDay(0)))
  const from = dbItem('河边晚饭').id
  const leg = () => db.legs.find((l) => l.from_item_id === from)
  const open = async () => {
    await user.click(await screen.findByRole('button', { name: /^(加一段怎么走|改这一段)：河边晚饭 → 河畔旅舍$/ }))
    await screen.findByRole('dialog', { name: '这一段怎么走' })
  }
  await open()
  const sheet = () => within(screen.getByRole('dialog'))
  const box = (label: string) => sheet().getByRole('textbox', { name: label })
  const write = (label: string, text: string) => user.type(box(label), text)
  const press = async (label: string) => user.click(await sheet().findByRole('button', { name: label }))
  /** Another member adds the leg first. */
  const theyAdd = async () => {
    const theirs: LegUpsert = {
      date: tripDay(0),
      from_item_id: from,
      to_item_id: null,
      mode: 'bus',
      line: '星原线',
      minutes: 24,
      cost: yen(900),
      cost_per_person: true,
      note: '走西口',
    }
    const { leg: added } = await upsertLeg(SAMPLE.bookId, theirs, null)
    db.legs = db.legs.map((l) => (l.id === added.id ? { ...l, updated_by_member_id: SAMPLE.members.he } : l))
    return theirs
  }
  return { user, leg, open, sheet, box, write, press, theyAdd }
}

describe('LegEditor — someone else added the same new leg first', () => {
  it('shows theirs and keeps what I typed; 用对方的 goes on from theirs', async () => {
    const { leg, open, sheet, box, write, press, theyAdd } = await openNewLeg()
    const theirs = await theyAdd()
    await write(MINUTES, '16')
    await press('保存')
    expect(await sheet().findByRole('alert')).toHaveTextContent('巴士 · 约 24 分钟')
    expect(box(MINUTES)).toHaveValue('16')
    await press('用对方的')
    expect(box(MINUTES)).toHaveValue('24')
    expect(leg()).toMatchObject({ ...theirs, version: 1 })
    await write('备注', '，上二楼')
    await press('保存')
    await closed()
    expect(leg()).toMatchObject({ ...theirs, note: '走西口，上二楼' })
    await open()
    expect(box('备注')).toHaveValue('走西口，上二楼')
  })

  it('还是用我的 writes what I filled in and keeps the rest of theirs, their mode too', async () => {
    const { leg, sheet, write, press, theyAdd } = await openNewLeg()
    const theirs = await theyAdd()
    await write(MINUTES, '16')
    await press('保存')
    await sheet().findByRole('alert')
    const sent = recordPuts()
    await press('还是用我的')
    await closed()
    const { date, from_item_id, to_item_id } = theirs
    expect(sent).toEqual([{ leg_id: leg()?.id, date, from_item_id, to_item_id, mode: 'bus', minutes: 16 }])
    expect(leg()).toMatchObject({ ...theirs, minutes: 16 })
  })

  it('还是用我的 writes my mode when I chose one', async () => {
    const { user, leg, sheet, press, theyAdd } = await openNewLeg()
    const theirs = await theyAdd()
    await user.selectOptions(sheet().getByRole('combobox', { name: '方式' }), '有轨电车')
    await press('保存')
    await press('还是用我的')
    await closed()
    expect(leg()).toMatchObject({ ...theirs, mode: 'tram' })
  })

  it('每人 without an amount does not clear their cost', async () => {
    const { user, leg, sheet, write, press, theyAdd } = await openNewLeg()
    const theirs = await theyAdd()
    await user.click(sheet().getByRole('radio', { name: '每人' }))
    await write(MINUTES, '16')
    await press('保存')
    await press('还是用我的')
    await closed()
    expect(leg()).toMatchObject({ ...theirs, minutes: 16 })
  })

  it('told after the sheet was closed, and opening it again shows theirs', async () => {
    const { leg, open, box, write, press, theyAdd } = await openNewLeg()
    await theyAdd()
    await write(MINUTES, '16')
    const { answered, release } = holdResponse('PUT')
    await press('保存')
    expect(await answered).toBe(400)
    await press('关闭面板')
    await release()
    expect(await screen.findByText(LATE)).toBeInTheDocument()
    await open()
    expect(box(MINUTES)).toHaveValue('24')
    expect(leg()?.minutes).toBe(24)
  })

  it('a field that is really wrong still says so', async () => {
    const { sheet, box, write, press, theyAdd } = await openNewLeg()
    await theyAdd()
    const error = { code: 'invalid_request', message: 'invalid request', details: { fields: ['minutes'] } }
    server.use(http.put('*/books/:bookId/legs', () => HttpResponse.json({ error }, { status: 400 })))
    await write(MINUTES, '16')
    await press('保存')
    expect(await screen.findByText('有几处填得不对，改一下再试。')).toBeInTheDocument()
    expect(sheet().queryByRole('alert')).not.toBeInTheDocument()
    expect(box(MINUTES)).toHaveValue('16')
  })

  it.each(['before', 'after'])('it was me: the first answer comes %s the second save, both are kept', async (when) => {
    const { leg, open, sheet, box, write, press } = await openNewLeg()
    await write(MINUTES, '16')
    const { answered, release } = holdResponse('PUT')
    await press('保存')
    expect(await answered).toBe(201)
    await press('关闭面板')
    await open()
    await write('备注', '走东口')
    if (when === 'before') await release()
    await press('保存')
    expect(await sheet().findByRole('alert')).toHaveTextContent('步行 · 约 16 分钟')
    expect(box('备注')).toHaveValue('走东口')
    await press('还是用我的')
    await closed()
    if (when === 'after') await release()
    expect(leg()).toMatchObject({ minutes: 16, note: '走东口' })
  })
})

describe('LegEditor — the page was left before the answer', () => {
  it.each([
    ['保存', 'PUT'],
    ['删掉这一段', 'DELETE'],
  ])('a conflict from %s is still told', async (button, method) => {
    const { router, leg, theySave, write, press } = await openLeg()
    theySave({ minutes: 24 })
    await write('备注', '走东口')
    const { answered, release } = holdResponse(method)
    await press(button)
    expect(await answered).toBe(409)
    await act(() => router.navigate('/'))
    await closed()
    await release()
    expect(screen.getByText(LATE)).toBeInTheDocument()
    expect(leg()).toMatchObject({ minutes: 24, version: 2 })
  })
})

describe('LegEditor — the leg was deleted and the day read again behind the sheet', () => {
  it('用对方的 does not put the deleted leg back on the page', async () => {
    const { theySave, theyDelete, write, press, sheet } = await openLeg()
    theySave({ minutes: 50 })
    await write('备注', '走东口')
    await press('保存')
    await sheet.findByRole('alert')
    const add = await theyDelete()
    await press('用对方的')
    await press('关闭面板')
    await closed()
    expect(screen.getByRole('button', { name: add })).toBeInTheDocument()
    expect(screen.queryByText(/约 50 分钟/)).not.toBeInTheDocument()
  })

  it('nor does 还是用我的 when I took back all of my changes', async () => {
    const { theySave, theyDelete, write, press, sheet } = await openLeg()
    theySave({ minutes: 50 })
    await write(COST, '700')
    await press('保存')
    await sheet.findByRole('alert')
    const add = await theyDelete()
    await write(COST, '600')
    await press('还是用我的')
    await closed()
    expect(screen.getByRole('button', { name: add })).toBeInTheDocument()
  })

  it('nor does 保存 when I changed nothing', async () => {
    const { theyDelete, press } = await openLeg()
    const add = await theyDelete()
    await press('保存')
    await closed()
    expect(screen.getByRole('button', { name: add })).toBeInTheDocument()
  })
})

it('LegEditor — reading the day again after 用对方的 keeps what I typed since', async () => {
  const { theySave, box, write, press } = await openLeg()
  theySave({ minutes: 50 })
  await write('备注', '走东口')
  await press('保存')
  await press('用对方的')
  await write('备注', '走西口')
  theySave({ minutes: 55 })
  readAgain()
  await screen.findByText(/^巴士 · 约 55 分钟/)
  expect(box('备注')).toHaveValue('走西口')
})
