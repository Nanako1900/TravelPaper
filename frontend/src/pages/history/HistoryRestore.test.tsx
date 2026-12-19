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

  it('restores a whole AI group: added routes go to the trash, times go back', async () => {
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '恢复这一组（5 处）' }))

    expect(await screen.findByText('已恢复 5 处')).toBeInTheDocument()
    await waitFor(() => expect(sampleItem(9)?.time).toEqual(exact('10:30')))
    expect(sampleItem(11)?.time).toEqual(exact('15:00'))
    expect(db.legs.find((l) => l.id === uuid(0x304))).toBeUndefined()
    expect(db.trash.some((t) => t.value.id === uuid(0x304))).toBe(true)
    expect(await within(banner()).findByText('之后改了 1 处，都是手动改的')).toBeInTheDocument()
  })

  it('skips a difference someone changed after I looked, and says which', async () => {
    const { user } = renderApp(path)
    await screen.findByText('竹林步道')
    const bamboo = sampleItem(7) as Item
    put('items', bamboo.id, { ...bamboo, note: '小禾刚加的备注', version: bamboo.version + 1 })

    await user.click(within(diffRow('竹林步道')).getByRole('button', { name: '恢复' }))
    expect(await screen.findByText('没能恢复：都跳过了')).toBeInTheDocument()
    expect(screen.getByText('一处都没有恢复。跳过了 1 处：「竹林步道」之后又被改过')).toBeInTheDocument()
    expect(sampleItem(7)?.time).toEqual(exact('14:30'))
  })

  it('words a ledger difference skipped because the accounts are settled', async () => {
    server.use(
      http.post('*/api/v1/books/:bookId/compare/restore', () =>
        HttpResponse.json({
          change_set: null,
          results: [
            { entry_id: 'expense:x', title: '河畔旅舍 2 晚', entity: 'expense', outcome: 'skipped', reason: 'settled' },
          ],
          pre_snapshot_id: null,
        }),
      ),
    )
    const { user } = renderApp(path)
    await screen.findByText('竹林步道')
    await user.click(within(diffRow('竹林步道')).getByRole('button', { name: '恢复' }))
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

  it('saves now as the 定稿 in one go', async () => {
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '存一版' }))
    const sheet = await screen.findByRole('dialog', { name: '存一版' })
    await user.type(within(sheet).getByLabelText('起个名字'), '大家都同意了')
    await user.click(within(sheet).getByRole('switch', { name: '同时设为定稿' }))
    await user.click(within(sheet).getByRole('button', { name: '存下来' }))
    expect(await screen.findByText('已存为定稿')).toBeInTheDocument()
    expect(await within(banner()).findByText('和定稿一样，没有改动。')).toBeInTheDocument()
    expect(within(version('大家都同意了')).getByText('定稿')).toBeInTheDocument()
  })

  it('sets another version as the 定稿, and undoes it', async () => {
    const { user } = renderApp(path)
    await screen.findByRole('heading', { name: '各版' })
    await user.click(within(version('订完酒店')).getByRole('button', { name: '设为定稿' }))

    expect(await screen.findByText('已设为定稿')).toBeInTheDocument()
    expect(await within(banner()).findByText('之后改了 7 处，其中 6 处经 AI')).toBeInTheDocument()
    expect(db.snapshots.find((s) => s.id === SAMPLE_HISTORY.snapshots.hotelsBooked)?.is_current_final).toBe(true)
    expect(within(version(/^定稿 · /)).getByText('以前的定稿')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() =>
      expect(db.snapshots.find((s) => s.id === SAMPLE_HISTORY.snapshots.final)?.is_current_final).toBe(true),
    )
    expect(await within(banner()).findByText('之后改了 6 处，其中 5 处经 AI')).toBeInTheDocument()
  })
})
