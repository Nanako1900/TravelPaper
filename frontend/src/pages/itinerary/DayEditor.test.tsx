import { focusManager } from '@tanstack/react-query'
import { screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { patchDay, type DayPatch } from '@/api/days'
import { routes } from '@/app/paths'
import { daySummary } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { server } from '@/mocks/server'
import { renderApp } from '@/test/render'
import { tripDay } from '@/test/sampleData'

const stored = () => daySummary(SAMPLE.bookId, tripDay(0))
/** Another member saves the day first. */
const theySave = (patch: DayPatch) => patchDay(SAMPLE.bookId, stored(), patch)

async function openDay() {
  const { user } = renderApp(routes.day(SAMPLE.bookId, tripDay(0)))
  await user.click(await screen.findByRole('button', { name: '改这一天' }))
  const sheet = within(await screen.findByRole('dialog', { name: '改这一天' }))
  const city = sheet.getByRole('textbox', { name: '城市' })
  const title = sheet.getByRole('textbox', { name: '这一天叫什么' })
  const write = async (input: HTMLElement, text: string) => {
    await user.clear(input)
    if (text) await user.type(input, text)
  }
  const press = async (name: string) => user.click(await sheet.findByRole('button', { name }))
  return { city, title, write, press, sheet }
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
    // Back in the tab after a minute: the day is read again behind the sheet.
    vi.spyOn(Date, 'now').mockReturnValue(Date.now() + 60_000)
    focusManager.setFocused(false)
    focusManager.setFocused(true)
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
