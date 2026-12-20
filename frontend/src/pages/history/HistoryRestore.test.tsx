import { screen, waitFor, within } from '@testing-library/react'
import { HttpResponse, http } from 'msw'
import { describe, expect, it } from 'vitest'
import type { Item } from '@/api/types'
import { routes } from '@/app/paths'
import { db, put } from '@/mocks/db'
import { SAMPLE_HISTORY } from '@/mocks/fixtures/sampleHistory'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { uuid } from '@/mocks/ids'
import { server } from '@/mocks/server'
import { renderApp } from '@/test/render'
import { diffRow, sampleItem, version } from './testUtils'

const path = routes.history(SAMPLE.bookId)
const exact = (start: string) => ({ kind: 'exact', start })
const banner = () => screen.getByRole('region', { name: '和定稿相比' })

describe('HistoryPage — restoring', () => {
  it('restores one difference, says so, and undoes it from the toast', async () => {
    const { user } = renderApp(path)
    await screen.findByText('竹林步道')
    await user.click(within(diffRow('竹林步道')).getByRole('button', { name: '恢复' }))

    expect(await screen.findByText('已恢复 1 处')).toBeInTheDocument()
    expect(screen.getByText('恢复了 1 处。')).toBeInTheDocument()
    await waitFor(() => expect(sampleItem(7)?.time).toEqual(exact('14:00')))
    expect(await within(banner()).findByText('之后改了 5 处，其中 5 处经 AI')).toBeInTheDocument()
    expect(db.changeSets[0]?.actor.via).toBe('web')

    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(sampleItem(7)?.time).toEqual(exact('14:30')))
    expect(await within(banner()).findByText('之后改了 6 处，其中 5 处经 AI')).toBeInTheDocument()
  })

  it('restores a whole AI group by its change set: added routes go to the trash, times go back', async () => {
    const restored: unknown[] = []
    server.events.on('request:start', ({ request }) => {
      if (request.url.endsWith('/compare/restore'))
        void request
          .clone()
          .json()
          .then((b) => restored.push(b))
    })
    const { user } = renderApp(path)
    const ai = (await screen.findByText('经 AI · 5 处')).closest('li') as HTMLElement
    await user.click(within(ai).getByRole('button', { name: '恢复这一组改动' }))

    expect(await screen.findByText('已恢复 5 处')).toBeInTheDocument()
    await waitFor(() => expect(sampleItem(9)?.time).toEqual(exact('10:30')))
    expect(sampleItem(11)?.time).toEqual(exact('15:00'))
    expect(db.legs.find((l) => l.id === uuid(0x304))).toBeUndefined()
    expect(db.trash.some((t) => t.value.id === uuid(0x304))).toBe(true)
    expect(await within(banner()).findByText('之后改了 1 处，都是手动改的')).toBeInTheDocument()
    expect(restored).toEqual([{ change_set_id: uuid(0x501) }])
    server.events.removeAllListeners()
  })

  it('sends the version seen as If-Match; when someone changed it since, says so and refreshes', async () => {
    const seen: (string | null)[] = []
    server.events.on('request:start', ({ request }) => {
      if (request.url.endsWith('/compare/restore')) seen.push(request.headers.get('If-Match'))
    })
    const { user } = renderApp(path)
    await screen.findByText('竹林步道')
    const bamboo = sampleItem(7) as Item
    put('items', bamboo.id, { ...bamboo, note: '小禾刚加的备注', version: bamboo.version + 1 })

    await user.click(within(diffRow('竹林步道')).getByRole('button', { name: '恢复' }))
    expect(await screen.findByText('这一处刚被改过，对比已经更新，再看一眼。')).toBeInTheDocument()
    expect(seen).toEqual([`"${bamboo.version}"`])
    expect(sampleItem(7)?.time).toEqual(exact('14:30'))
    expect(screen.queryByRole('button', { name: '撤回' })).not.toBeInTheDocument()
    server.events.removeAllListeners()
  })

  it('restores a thing that is gone now with If-Match "0"', async () => {
    const seen: (string | null)[] = []
    server.events.on('request:start', ({ request }) => {
      if (request.url.endsWith('/compare/restore')) seen.push(request.headers.get('If-Match'))
    })
    const bamboo = sampleItem(7) as Item
    put('items', bamboo.id, null)
    const { user } = renderApp(path)
    const row = await waitFor(() => diffRow('竹林步道'))
    expect(within(row).getByText('− 删除')).toBeInTheDocument()
    await user.click(within(row).getByRole('button', { name: '恢复' }))
    expect(await screen.findByText('已恢复 1 处')).toBeInTheDocument()
    expect(seen).toEqual(['"0"'])
    expect(sampleItem(7)?.time).toEqual(exact('14:00'))
    server.events.removeAllListeners()
  })

  it('words a ledger difference skipped because the accounts are settled', async () => {
    server.use(
      http.post('*/api/v1/books/:bookId/compare/restore', () =>
        HttpResponse.json({
          change_set_id: null,
          restored: 0,
          skipped: [{ entity: 'expense', entity_id: uuid(0x801), date: null, reason: 'settled' }],
        }),
      ),
    )
    const { user } = renderApp(path)
    await screen.findByText('一共 6 处，其中 5 处经 AI')
    await user.selectOptions(screen.getByLabelText('从这一版'), SAMPLE_HISTORY.snapshots.beforeHotel)
    await user.click(within(await screen.findByRole('region', { name: '账本' })).getByRole('button', { name: '恢复' }))
    expect(await screen.findByText('没能恢复：都跳过了')).toBeInTheDocument()
    expect(await screen.findByText('一处都没有恢复。跳过了 1 处：「河畔旅舍 2 晚」账已经结清')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '撤回' })).not.toBeInTheDocument()
  })

  it('restores a whole version in the chosen scopes, after saving a version of now', async () => {
    const { user } = renderApp(path)
    await screen.findByRole('heading', { name: '各版' })
    const list = within(screen.getByRole('region', { name: '各版' }))
    const before = list.getAllByRole('listitem', { name: /^小禾的 AI 改动前/ }).at(-1) as HTMLElement
    await user.click(within(before).getByRole('button', { name: '整版恢复' }))

    const sheet = await screen.findByRole('dialog', { name: /^整版恢复到「小禾的 AI 改动前/ })
    expect(within(sheet).getByRole('checkbox', { name: '行程和路段' })).toBeChecked()
    expect(within(sheet).getByRole('checkbox', { name: '预订' })).toBeChecked()
    expect(within(sheet).getByRole('checkbox', { name: '页面' })).toBeChecked()
    expect(within(sheet).getByRole('checkbox', { name: '账本' })).not.toBeChecked()
    await user.click(within(sheet).getByRole('button', { name: '恢复' }))

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(await screen.findByText('已恢复 8 处')).toBeInTheDocument()
    expect(screen.getByText(/^恢复之前存了一版：恢复前 · \d+\/\d+ \d\d:\d\d。$/)).toBeInTheDocument()
    const hotel = db.bookings.find((b) => b.id === SAMPLE.bookings.hotelA)
    expect(hotel?.status).toBe('todo')
    // The ledger was left alone.
    expect(db.expenses.some((e) => e.description === '河畔旅舍 2 晚')).toBe(true)
    expect(db.snapshots.some((s) => s.kind === 'auto_restore')).toBe(true)
    expect(await screen.findByRole('listitem', { name: /^恢复前 · / })).toBeInTheDocument()

    // A whole-version restore is a change set like any other: 撤回 puts it all back.
    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(db.bookings.find((b) => b.id === SAMPLE.bookings.hotelA)?.status).toBe('booked'))
  })

  it('restores the ledger only when it is ticked, and cannot restore with nothing ticked', async () => {
    const { user } = renderApp(path)
    await screen.findByRole('heading', { name: '各版' })
    const list = within(screen.getByRole('region', { name: '各版' }))
    const before = list.getAllByRole('listitem', { name: /^小禾的 AI 改动前/ }).at(-1) as HTMLElement
    await user.click(within(before).getByRole('button', { name: '整版恢复' }))
    const sheet = await screen.findByRole('dialog')
    for (const name of ['行程和路段', '预订', '页面']) await user.click(within(sheet).getByRole('checkbox', { name }))
    expect(within(sheet).getByText('至少选一项。')).toBeInTheDocument()
    expect(within(sheet).getByRole('button', { name: '恢复' })).toBeDisabled()

    await user.click(within(sheet).getByRole('checkbox', { name: '账本' }))
    await user.click(within(sheet).getByRole('button', { name: '恢复' }))
    expect(await screen.findByText('已恢复 1 处')).toBeInTheDocument()
    expect(db.expenses.some((e) => e.description === '河畔旅舍 2 晚')).toBe(false)
  })
})

describe('HistoryPage — versions and the 定稿', () => {
  it('saves a version with a name', async () => {
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '存一版' }))
    const sheet = await screen.findByRole('dialog', { name: '存一版' })
    await user.click(within(sheet).getByRole('button', { name: '存下来' }))
    expect(await within(sheet).findByText('写个名字，之后好找。')).toBeInTheDocument()

    await user.type(within(sheet).getByLabelText('起个名字'), '出发前')
    await user.click(within(sheet).getByRole('button', { name: '存下来' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(await screen.findByText('已存一版「出发前」')).toBeInTheDocument()
    expect(await within(version('出发前')).findByText(/和现在一样$/)).toBeInTheDocument()
    expect(db.snapshots.find((s) => s.name === '出发前')?.kind).toBe('manual')
  })

  it('saves now as the 定稿 in one request, with no extra manual copy (openapi 0.7.0 final: true)', async () => {
    const calls: { url: string; body: unknown }[] = []
    server.events.on('request:start', ({ request }) => {
      if (request.method === 'POST' && /\/snapshots(\/[^/]+\/set-final)?$/.test(request.url))
        void request
          .clone()
          .json()
          .then((body: unknown) => calls.push({ url: request.url, body }))
    })
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '存一版' }))
    const sheet = await screen.findByRole('dialog', { name: '存一版' })
    await user.type(within(sheet).getByLabelText('起个名字'), '大家都同意了')
    await user.click(within(sheet).getByRole('switch', { name: '同时设为定稿' }))
    await user.click(within(sheet).getByRole('button', { name: '存下来' }))
    expect(await screen.findByText('已存为定稿')).toBeInTheDocument()
    expect(await within(banner()).findByText('和定稿一样，没有改动。')).toBeInTheDocument()
    expect(calls).toEqual([
      { url: expect.stringMatching(/\/snapshots$/) as unknown, body: { name: '大家都同意了', final: true } },
    ])
    const saved = db.snapshots.filter((s) => s.name === '大家都同意了')
    expect(saved.map((s) => [s.kind, s.is_current_final])).toEqual([['final', true]])
    const rows = within(screen.getByRole('region', { name: '各版' })).getAllByRole('listitem', { name: '大家都同意了' })
    expect(rows.filter((r) => within(r).queryByText('定稿'))).toHaveLength(1)
  })

  it('saves an ordinary version with final: false', async () => {
    const bodies: unknown[] = []
    server.events.on('request:start', ({ request }) => {
      if (request.method === 'POST' && request.url.endsWith('/snapshots'))
        void request
          .clone()
          .json()
          .then((b: unknown) => bodies.push(b))
    })
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '存一版' }))
    const sheet = await screen.findByRole('dialog', { name: '存一版' })
    await user.type(within(sheet).getByLabelText('起个名字'), '订完酒店之后')
    await user.click(within(sheet).getByRole('button', { name: '存下来' }))
    expect(await screen.findByText(/已存一版/)).toBeInTheDocument()
    expect(bodies).toEqual([{ name: '订完酒店之后', final: false }])
    expect(db.snapshots.find((s) => s.name === '订完酒店之后')).toMatchObject({
      kind: 'manual',
      is_current_final: false,
    })
  })

  it('sets another version as the 定稿, and undoes it', async () => {
    const { user } = renderApp(path)
    await screen.findByRole('heading', { name: '各版' })
    await user.click(within(version('订完酒店')).getByRole('button', { name: '设为定稿' }))

    expect(await screen.findByText('已设为定稿')).toBeInTheDocument()
    expect(await within(banner()).findByText('之后改了 7 处，其中 6 处经 AI')).toBeInTheDocument()
    // set-final copies the version into a new 定稿 with the same name; the source stays as it was.
    const current = () => db.snapshots.find((s) => s.is_current_final)
    expect(current()).toMatchObject({ kind: 'final', name: '订完酒店' })
    expect(db.snapshots.find((s) => s.id === SAMPLE_HISTORY.snapshots.hotelsBooked)?.kind).toBe('manual')
    expect(await within(version('出发前定稿')).findByText('以前的定稿')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(current()?.name).toBe('出发前定稿'))
    expect(await within(banner()).findByText('之后改了 6 处，其中 5 处经 AI')).toBeInTheDocument()
  })

  it('names an automatic version when making it the 定稿', async () => {
    const bodies: unknown[] = []
    server.events.on('request:start', ({ request }) => {
      if (request.url.endsWith('/set-final'))
        void request
          .clone()
          .json()
          .then((b) => bodies.push(b))
    })
    const { user } = renderApp(path)
    await screen.findByRole('heading', { name: '各版' })
    await user.click(within(version(/当天第一次改动前$/)).getByRole('button', { name: '设为定稿' }))
    expect(await screen.findByText('已设为定稿')).toBeInTheDocument()
    expect(bodies).toEqual([{ name: expect.stringMatching(/^\d+\/\d+ 当天第一次改动前$/) as unknown }])
    expect(db.snapshots.find((s) => s.is_current_final)?.name).toMatch(/当天第一次改动前$/)
    server.events.removeAllListeners()
  })
})
