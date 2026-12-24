import { focusManager } from '@tanstack/react-query'
import { act, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { patchDay, type DayPatch } from '@/api/days'
import { routes } from '@/app/paths'
import { daySummary } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { server } from '@/mocks/server'
import { formatDayLabel } from '@/lib/time'
import { holdResponse } from '@/test/holdResponse'
import { renderApp } from '@/test/render'
import { tripDay } from '@/test/sampleData'

const stored = (n = 0) => daySummary(SAMPLE.bookId, tripDay(n))
/** Another member saves the day first. */
const theySave = (patch: DayPatch) => patchDay(SAMPLE.bookId, stored(), patch)

async function openDay() {
  const { user, router } = renderApp(routes.day(SAMPLE.bookId, tripDay(0)))
  await user.click(await screen.findByRole('button', { name: '改这一天' }))
  const sheet = within(await screen.findByRole('dialog', { name: '改这一天' }))
  const city = sheet.getByRole('textbox', { name: '城市' })
  const title = sheet.getByRole('textbox', { name: '这一天叫什么' })
  const write = async (input: HTMLElement, text: string) => {
    await user.clear(input)
    if (text) await user.type(input, text)
  }
  const press = async (name: string) => user.click(await sheet.findByRole('button', { name }))
  return { user, router, city, title, write, press, sheet }
}

const closed = () => waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

/** Back in the tab after a minute: the day is read again behind the sheet. */
function readAgain() {
  vi.spyOn(Date, 'now').mockReturnValue(Date.now() + 60_000)
  focusManager.setFocused(false)
  focusManager.setFocused(true)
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

describe('DayEditor — 还是用我的 keeps what I did not touch', () => {
  it('keeps their title when I only changed the city', async () => {
    const { city, write, press } = await openDay()
    await theySave({ title: '到达和夜市' })
    await write(city, '星原')
    await press('保存')
    await press('还是用我的')
    await closed()
    expect(stored()).toMatchObject({ city: '星原', title: '到达和夜市' })
  })

  it('keeps both of their changes through a second conflict', async () => {
    const { city, write, press, sheet } = await openDay()
    await theySave({ title: '到达和夜市' })
    await write(city, '星原')
    await press('保存')
    await sheet.findByRole('alert')
    await theySave({ title: '到达、夜市和温泉' })
    await press('还是用我的')
    await waitFor(() => expect(sheet.getByRole('alert')).toHaveTextContent('到达、夜市和温泉'))
    await press('还是用我的')
    await closed()
    expect(stored()).toMatchObject({ city: '星原', title: '到达、夜市和温泉' })
  })

  it('on the same field, mine wins with 还是用我的 and theirs with 用对方的', async () => {
    const { city, write, press } = await openDay()
    await theySave({ city: '雾川南' })
    await write(city, '星原')
    await press('保存')
    await press('用对方的')
    expect(city).toHaveValue('雾川南')
    await theySave({ city: '雾川北' })
    await write(city, '星原')
    await press('保存')
    await press('还是用我的')
    await closed()
    expect(stored().city).toBe('星原')
  })

  it('sends what I typed after the conflict appeared', async () => {
    const { city, title, write, press, sheet } = await openDay()
    await theySave({ title: '到达和夜市' })
    await write(city, '星原')
    await press('保存')
    await sheet.findByRole('alert')
    await write(city, '星原北')
    await write(title, '看夜景')
    await press('还是用我的')
    await closed()
    expect(stored()).toMatchObject({ city: '星原北', title: '看夜景' })
  })

  it('keeps my text and still asks when their version arrives while I type', async () => {
    const { city, write, press } = await openDay()
    await write(city, '星原')
    await theySave({ title: '到达和夜市' })
    readAgain()
    await screen.findByRole('heading', { level: 2, name: /到达和夜市/, hidden: true })
    expect(city).toHaveValue('星原')
    await press('保存')
    await press('还是用我的')
    await closed()
    expect(stored()).toMatchObject({ city: '星原', title: '到达和夜市' })
  })
})

describe('DayEditor — sends only what changed', () => {
  it('clearing a field is a change; the other field is not sent', async () => {
    const sent = recordPatches()
    const { city, write, press } = await openDay()
    await write(city, '')
    await press('保存')
    await closed()
    expect(sent).toEqual([{ city: null }])
  })

  it('sends nothing when nothing changed', async () => {
    const sent = recordPatches()
    const { press } = await openDay()
    await press('保存')
    await closed()
    expect(screen.getByText('没有改动')).toBeInTheDocument()
    expect(sent).toEqual([])
  })
})

describe('DayEditor — 还是用我的 after taking back all of my changes', () => {
  it('sends nothing, and opening it again shows what is stored now', async () => {
    const sent = recordPatches()
    const { user, city, write, press, sheet } = await openDay()
    await theySave({ title: '到达和夜市' })
    await write(city, '星原')
    await press('保存')
    await sheet.findByRole('alert')
    await write(city, '雾川')
    sent.length = 0
    await press('还是用我的')
    await closed()
    expect(sent).toEqual([])
    await user.click(screen.getByRole('button', { name: '改这一天' }))
    expect(await screen.findByRole('textbox', { name: '这一天叫什么' })).toHaveValue('到达和夜市')
  })

  it('does not put an older version over one that was read since', async () => {
    const { user, city, write, press, sheet } = await openDay()
    await theySave({ title: '到达和夜市' })
    await write(city, '星原')
    await press('保存')
    await sheet.findByRole('alert')
    await theySave({ title: '到达、夜市和温泉' })
    readAgain()
    await screen.findByRole('heading', { level: 2, name: /到达、夜市和温泉/, hidden: true })
    await write(city, '雾川')
    await press('还是用我的')
    await closed()
    await user.click(screen.getByRole('button', { name: '改这一天' }))
    expect(await screen.findByRole('textbox', { name: '这一天叫什么' })).toHaveValue('到达、夜市和温泉')
  })
})

describe('DayEditor — an answer that comes after the sheet was closed', () => {
  const LATE = '刚才的改动没有保存，有人先改过。'

  it('a conflict on one day does not show on another day, which saves as usual', async () => {
    const { user, city, write, press } = await openDay()
    await theySave({ title: '到达和夜市' })
    await write(city, '星原')
    const { answered, release } = holdResponse('PATCH')
    await press('保存')
    expect(await answered).toBe(409)
    await press('关闭面板')
    await user.click(screen.getByRole('button', { name: formatDayLabel(tripDay(1)) }))
    await screen.findByRole('heading', { level: 2, name: /雾川一日/ })
    await user.click(await screen.findByRole('button', { name: '改这一天' }))
    const other = within(await screen.findByRole('dialog'))
    await release()
    expect(other.queryByRole('alert')).not.toBeInTheDocument()
    expect(screen.getByText(LATE)).toBeInTheDocument()
    await user.type(other.getByRole('textbox', { name: '城市' }), '北')
    await user.click(other.getByRole('button', { name: '保存' }))
    await closed()
    expect(stored(1)).toMatchObject({ city: '雾川北', title: '雾川一日' })
    expect(stored(0)).toMatchObject({ city: '雾川', title: '到达和夜市' })
  })

  it('a conflict does not show in the same day opened again', async () => {
    const { user, city, write, press } = await openDay()
    await theySave({ title: '到达和夜市' })
    await write(city, '星原')
    const { answered, release } = holdResponse('PATCH')
    await press('保存')
    expect(await answered).toBe(409)
    await press('关闭面板')
    await user.click(screen.getByRole('button', { name: '改这一天' }))
    const again = within(await screen.findByRole('dialog'))
    expect(again.getByRole('button', { name: '保存' })).toBeEnabled()
    await release()
    expect(again.queryByRole('alert')).not.toBeInTheDocument()
    expect(screen.getByText(LATE)).toBeInTheDocument()
  })

  it('a success does not close the sheet opened since', async () => {
    const { user, city, write, press } = await openDay()
    await write(city, '星原')
    const { answered, release } = holdResponse('PATCH')
    await press('保存')
    expect(await answered).toBe(200)
    await press('关闭面板')
    await user.click(screen.getByRole('button', { name: '改这一天' }))
    const title = await screen.findByRole('textbox', { name: '这一天叫什么' })
    await write(title, '看夜景')
    await release()
    expect(title).toBeInTheDocument()
    expect(title).toHaveValue('看夜景')
    expect(screen.getByText('已保存')).toBeInTheDocument()
  })

  it.each([
    ['the book list', '/'],
    ['another day', routes.day(SAMPLE.bookId, tripDay(1))],
  ])('a conflict is still told after leaving for %s with the sheet open', async (_to, path) => {
    const { router, city, write, press } = await openDay()
    await theySave({ title: '到达和夜市' })
    await write(city, '星原')
    const { answered, release } = holdResponse('PATCH')
    await press('保存')
    expect(await answered).toBe(409)
    await act(() => router.navigate(path))
    await closed()
    await release()
    expect(screen.getByText(LATE)).toBeInTheDocument()
    expect(stored()).toMatchObject({ city: '雾川', title: '到达和夜市' })
  })
})
