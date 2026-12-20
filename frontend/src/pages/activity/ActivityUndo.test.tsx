import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import type { Item } from '@/api/types'
import { routes } from '@/app/paths'
import { patchDay } from '@/api/days'
import { db, daySummary } from '@/mocks/db'
import { formatMonthDay } from '@/lib/time'
import { startDate } from '@/test/sampleData'
import { SAMPLE_CHANGES } from '@/mocks/fixtures/sampleChanges'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { uuid } from '@/mocks/ids'
import { renderApp } from '@/test/render'
import { entry } from './testUtils'

const path = routes.activity(SAMPLE.bookId)
const DAY_THREE = '给第 3 天写了每段怎么走'
const MORNING = '把雾川一日的博物馆挪到上午，竹林步道改到下午三点'

const item = (n: number): Item | undefined => db.items.find((i) => i.id === uuid(0x200 + n))
const status = (id: string) => db.changeSets.find((c) => c.id === id)?.status

describe('ActivityPage undo', () => {
  it('undoes a whole AI group; the undo shows up as a change of its own', async () => {
    const { user } = renderApp(path)
    await screen.findByText(DAY_THREE)
    await user.click(within(entry(DAY_THREE)).getByRole('button', { name: '整组撤回' }))

    expect(await screen.findByText('已撤回 5 处')).toBeInTheDocument()
    await waitFor(() => expect(within(entry(DAY_THREE)).getByText('已撤回')).toBeInTheDocument())
    expect(within(entry(DAY_THREE)).queryByRole('button', { name: '整组撤回' })).not.toBeInTheDocument()
    // The undo is a web change set: no server sentence, phrased from its operations.
    expect(await screen.findByText(/改了 5 处：「退房，寄存行李」、「入住星原山庄」等$/)).toBeInTheDocument()
    expect(item(9)?.time).toEqual({ kind: 'exact', start: '10:30' })
    expect(db.legs.some((l) => l.id === uuid(0x304))).toBe(false)
    expect(status(SAMPLE_CHANGES.dayThreeAi)).toBe('reverted')
  })

  it('undoes selected operations inside a group', async () => {
    const { user } = renderApp(path)
    await screen.findByText(DAY_THREE)
    const group = entry(DAY_THREE)
    await user.click(within(group).getByRole('button', { name: '展开每一处' }))
    await user.click(await within(group).findByRole('checkbox', { name: '选中：退房，寄存行李' }))
    expect(within(group).queryByRole('button', { name: '整组撤回' })).not.toBeInTheDocument()
    await user.click(within(group).getByRole('button', { name: '撤回选中的 1 处' }))

    expect(await screen.findByText('已撤回 1 处')).toBeInTheDocument()
    await waitFor(() => expect(within(entry(DAY_THREE)).getByText('撤回了一部分')).toBeInTheDocument())
    expect(item(9)?.time).toEqual({ kind: 'exact', start: '10:30' })
    expect(item(11)?.time).toEqual({ kind: 'exact', start: '14:00' })
    expect(status(SAMPLE_CHANGES.dayThreeAi)).toBe('partially_reverted')
    await waitFor(() =>
      expect(
        within(entry(DAY_THREE)).queryByRole('checkbox', { name: '选中：退房，寄存行李' }),
      ).not.toBeInTheDocument(),
    )
    expect(within(entry(DAY_THREE)).getByRole('button', { name: '整组撤回' })).toBeInTheDocument()
  })

  it('reports an operation skipped because it was changed since', async () => {
    const { user } = renderApp(path)
    await screen.findByText(MORNING)
    await user.click(within(entry(MORNING)).getByRole('button', { name: '整组撤回' }))

    expect(await screen.findByText('已撤回 1 处')).toBeInTheDocument()
    const outcome = await within(entry(MORNING)).findByText(/跳过了 1 处/)
    expect(outcome).toHaveTextContent('撤回了 1 处。跳过了 1 处，因为之后又被改过：竹林步道')
    expect(await within(entry(MORNING)).findByText('这一处跳过了：之后又被改过')).toBeInTheDocument()
    expect(item(5)?.time).toEqual({ kind: 'period', label: '下午' })
    expect(item(7)?.time).toEqual({ kind: 'exact', start: '14:30' })
    expect(status(SAMPLE_CHANGES.morningAi)).toBe('partially_reverted')
  })

  it('undoes a single manual save from its line, and the undo can be undone', async () => {
    const { user } = renderApp(path)
    const line = await screen.findByText(/改了日程「竹林步道」的时间$/)
    await user.click(within(line.closest('li') as HTMLElement).getByRole('button', { name: '撤回' }))
    expect(await screen.findByText('已撤回 1 处')).toBeInTheDocument()
    await waitFor(() => expect(item(7)?.time).toEqual({ kind: 'exact', start: '14:00' }))

    // The toast offers to undo the undo.
    const toast = screen.getByRole('status', { name: '' })
    await user.click(within(toast).getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(item(7)?.time).toEqual({ kind: 'exact', start: '14:30' }))
  })
})

describe('ActivityPage — day edits', () => {
  it('words a day edit by its date and undoes it through the same revert', async () => {
    const date = startDate()
    await patchDay(SAMPLE.bookId, daySummary(SAMPLE.bookId, date), { city: '星原' })
    const { user } = renderApp(path)
    const line = await screen.findByText(new RegExp(`改了 ${formatMonthDay(date)} 的城市$`))
    const group = line.closest('li') as HTMLElement
    expect(within(group).queryByText(/改了 0 处/)).not.toBeInTheDocument()
    await user.click(within(group).getByRole('button', { name: '撤回' }))
    expect(await screen.findByText('已撤回 1 处')).toBeInTheDocument()
    await waitFor(() => expect(daySummary(SAMPLE.bookId, date).city).toBe('雾川'))
  })
})

describe('ActivityPage trash', () => {
  it('lists what was deleted and restores it', async () => {
    const i = db.bookings.findIndex((b) => b.id === SAMPLE.bookings.sim)
    const [sim] = db.bookings.splice(i, 1)
    if (!sim) throw new Error('fixture')
    db.trash.push({
      id: 'trash-sim-1',
      entity: 'bookings',
      value: sim,
      deleted_at: new Date().toISOString(),
      deleted_by_member_id: SAMPLE.members.me,
    })

    const { user } = renderApp(path)
    const trash = (await screen.findByRole('heading', { name: '回收站' })).closest('section') as HTMLElement
    const restore = await within(trash).findByRole('button', { name: '恢复「预订 · 办电话卡」' })
    expect(within(trash).getByText(/^你删于 \d+\/\d+ \d\d:\d\d · \d+\/\d+ 前可以恢复$/)).toBeInTheDocument()
    await user.click(restore)

    expect(await screen.findByText('已恢复')).toBeInTheDocument()
    await waitFor(() => expect(within(trash).getByText('回收站是空的。')).toBeInTheDocument())
    expect(db.bookings.some((b) => b.id === SAMPLE.bookings.sim)).toBe(true)
    expect(await screen.findByText(/加了预订「办电话卡」$/)).toBeInTheDocument()
  })

  it('restores only the deletion it shows, never a later deletion of the same thing', async () => {
    const i = db.bookings.findIndex((b) => b.id === SAMPLE.bookings.sim)
    const [sim] = db.bookings.splice(i, 1)
    if (!sim) throw new Error('fixture')
    const older = new Date(Date.now() - 3_600_000).toISOString()
    db.trash.push({ id: 'trash-old', entity: 'bookings', value: sim, deleted_at: older, deleted_by_member_id: null })

    const { user } = renderApp(path)
    const trash = (await screen.findByRole('heading', { name: '回收站' })).closest('section') as HTMLElement
    const restore = await within(trash).findByRole('button', { name: '恢复「预订 · 办电话卡」' })

    // Meanwhile someone restored it, renamed it, and deleted it again: a newer deletion.
    db.trash = db.trash.filter((t) => t.id !== 'trash-old')
    const renamed = { ...sim, title: '办两张电话卡', version: sim.version + 1 }
    db.trash.push({
      id: 'trash-new',
      entity: 'bookings',
      value: renamed,
      deleted_at: new Date().toISOString(),
      deleted_by_member_id: SAMPLE.members.he,
    })

    await user.click(restore)
    expect(await screen.findByText('找不到这条内容，可能已经被删掉了。')).toBeInTheDocument()
    expect(db.bookings.some((b) => b.id === SAMPLE.bookings.sim)).toBe(false)
    expect(db.trash.map((t) => t.id)).toEqual(['trash-new'])
  })

  it('names whoever deleted it, as recorded when it was deleted', async () => {
    const first = renderApp(routes.bookings(SAMPLE.bookId))
    await screen.findByText('办电话卡')
    await first.user.click(screen.getByRole('button', { name: '改「办电话卡」' }))
    await first.user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '删除' }))
    await waitFor(() => expect(db.trash.some((t) => t.value.id === SAMPLE.bookings.sim)).toBe(true))
    const deleted = db.trash.find((t) => t.value.id === SAMPLE.bookings.sim)
    expect(deleted?.deleted_by_member_id).toBe(SAMPLE.members.me)
    first.unmount()

    // Say 小禾 had deleted it: the trash names 小禾, not whoever is looking.
    if (deleted) deleted.deleted_by_member_id = SAMPLE.members.he
    renderApp(path)
    const trash = (await screen.findByRole('heading', { name: '回收站' })).closest('section') as HTMLElement
    expect(await within(trash).findByText(/^小禾删于 /)).toBeInTheDocument()
  })
})
