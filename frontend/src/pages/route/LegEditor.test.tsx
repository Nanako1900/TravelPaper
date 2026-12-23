import { focusManager } from '@tanstack/react-query'
import { screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Leg } from '@/api/types'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { server } from '@/mocks/server'
import { holdResponse } from '@/test/holdResponse'
import { renderApp } from '@/test/render'
import { tripDay } from '@/test/sampleData'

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
  const { user } = renderApp(routes.route(SAMPLE.bookId, tripDay(2)))
  const open = async (l: Leg) => {
    const name = `改这一段：${title(l.from_item_id)} → ${title(l.to_item_id)}`
    await user.click(await screen.findByRole('button', { name }))
    return within(await screen.findByRole('dialog', { name: '这一段怎么走' }))
  }
  const sheet = await open(leg())
  const box = (label: string) => sheet.getByRole('textbox', { name: label })
  const write = async (label: string, text: string) => {
    await user.clear(box(label))
    if (text) await user.type(box(label), text)
  }
  const press = async (label: string) => user.click(await sheet.findByRole('button', { name: label }))
  return { user, leg, theySave, open, box, write, press, sheet }
}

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
  const LATE = '刚才的改动没有保存，有人先改过。'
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
