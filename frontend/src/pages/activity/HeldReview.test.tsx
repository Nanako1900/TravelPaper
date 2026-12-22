import { screen, waitFor, within } from '@testing-library/react'
import { HttpResponse, http } from 'msw'
import { describe, expect, it } from 'vitest'
import type { Item } from '@/api/types'
import { routes } from '@/app/paths'
import { attentionPath } from '@/lib/attention'
import { db, put, type OpRecord } from '@/mocks/db'
import { SAMPLE_CHANGES } from '@/mocks/fixtures/sampleChanges'
import { SAMPLE_HISTORY } from '@/mocks/fixtures/sampleHistory'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { withOps } from '@/mocks/handlers/changes'
import { apiError } from '@/mocks/http'
import { uuid } from '@/mocks/ids'
import { server } from '@/mocks/server'
import { renderApp } from '@/test/render'
import { entry } from './testUtils'

const path = routes.activity(SAMPLE.bookId)
const MINE = '最后一天的早市改到 9 点，删了买点心那条'
const HIS = '给看星星那条加了一句备注'
const item = (n: number): Item | undefined => db.items.find((i) => i.id === uuid(0x200 + n))

describe('ActivityPage — reviewing a held group', () => {
  it('shows the owner every operation old → new, ready to confirm', async () => {
    renderApp(path)
    await screen.findByText(MINE)
    const mine = within(entry(MINE))
    expect(mine.getByText('你的 AI（Claude） · ', { exact: false })).toBeInTheDocument()
    expect(mine.getByText('经 AI · 2 处')).toBeInTheDocument()
    expect(mine.getByText('时间：8:30 → 9:00')).toBeInTheDocument()
    expect(mine.getByText('− 删除')).toBeInTheDocument()
    expect(mine.getByText('买点心带回家')).toBeInTheDocument()
    expect(mine.getByRole('button', { name: '生效' })).toBeEnabled()
  })

  it('lets another member see what waits and for whom, without deciding', async () => {
    const { user } = renderApp(path)
    await screen.findByText(HIS)
    const his = within(entry(HIS))
    expect(his.getByText('等小禾本人确认')).toBeInTheDocument()
    expect(his.queryByRole('button', { name: '生效' })).not.toBeInTheDocument()
    expect(his.queryByText(/^备注：/)).not.toBeInTheDocument()
    await user.click(his.getByRole('button', { name: '展开每一处' }))
    expect(await his.findByText('备注：带件厚外套 → 带件厚外套，再带一壶热水')).toBeInTheDocument()
  })

  it('says which operations were skipped because someone changed them meanwhile, and undoes the rest', async () => {
    const { user } = renderApp(path)
    await screen.findByText(MINE)
    const market = item(17) as Item
    put('items', market.id, { ...market, note: '小禾改的', version: market.version + 1 })

    await user.click(within(entry(MINE)).getByRole('button', { name: '生效' }))
    expect(await screen.findByText('生效了 1 处，跳过了 1 处')).toBeInTheDocument()
    const held = screen.getByRole('region', { name: '等确认' })
    expect(within(held).getByText('生效了 1 处。跳过了 1 处，因为这期间有人改过：早市')).toBeInTheDocument()
    await waitFor(() => expect(item(19)).toBeUndefined())
    expect(item(17)?.time).toEqual({ kind: 'exact', start: '08:30' })

    const toast = (await screen.findByText('生效了 1 处，跳过了 1 处')).closest('[role="status"]') as HTMLElement
    await user.click(within(toast).getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(item(19)).toBeDefined())
  })

  it('reads the confirmed group itself: nothing took effect, one skipped because the ledger is settled', async () => {
    server.use(
      http.post('*/api/v1/books/:bookId/changes/:csId/confirm', ({ params }) => {
        const cs = db.changeSets.find((c) => c.id === params.csId)
        if (!cs) return apiError('not_found')
        const body = {
          ...withOps(cs),
          status: 'discarded',
          skipped: [
            { op_id: `${cs.id}-0`, outcome: 'skipped', reason: 'settled' },
            { op_id: `${cs.id}-1`, outcome: 'skipped', reason: 'changed_since' },
          ],
        }
        return HttpResponse.json(body, { headers: { 'X-Change-Set': cs.id } })
      }),
    )
    const { user } = renderApp(path)
    await screen.findByText(MINE)
    await user.click(within(entry(MINE)).getByRole('button', { name: '生效' }))
    expect(await screen.findByText('一处都没生效：这期间都有人改过')).toBeInTheDocument()
    const toast = screen.getByText('一处都没生效：这期间都有人改过').closest('[role="status"]') as HTMLElement
    expect(within(toast).queryByRole('button', { name: '撤回' })).not.toBeInTheDocument()
    const held = screen.getByRole('region', { name: '等确认' })
    expect(within(held).getByText(/早市（账已经结清）/)).toBeInTheDocument()
  })

  it('says a move was skipped because what it was placed after is gone', async () => {
    server.use(
      http.post('*/api/v1/books/:bookId/changes/:csId/confirm', ({ params }) => {
        const cs = db.changeSets.find((c) => c.id === params.csId)
        if (!cs) return apiError('not_found')
        const skipped = [{ op_id: `${cs.id}-0`, outcome: 'skipped', reason: 'anchor_missing' }]
        return HttpResponse.json({ ...withOps(cs), op_count: 1, status: 'applied', skipped })
      }),
    )
    const { user } = renderApp(path)
    await screen.findByText(MINE)
    await user.click(within(entry(MINE)).getByRole('button', { name: '生效' }))
    const held = await screen.findByRole('region', { name: '等确认' })
    expect(await within(held).findByText(/早市（原来放在它前面的那一项已经移走或删掉）/)).toBeInTheDocument()
  })

  it('keeps 生效 off until every operation of a big group is loaded', async () => {
    const cs = db.changeSets.find((c) => c.id === SAMPLE_CHANGES.heldMine)
    const [first] = db.held.get(SAMPLE_CHANGES.heldMine) ?? []
    if (!cs || !first) throw new Error('fixture')
    const many: OpRecord[] = Array.from({ length: 25 }, () => first)
    db.held.set(SAMPLE_CHANGES.heldMine, many)
    cs.op_count = many.length

    const { user } = renderApp(path)
    await screen.findByText(MINE)
    const mine = within(entry(MINE))
    expect(mine.getByRole('button', { name: '生效' })).toBeDisabled()
    expect(mine.getByText('先看完全部 25 处才能生效，现在只显示了 20 处。')).toBeInTheDocument()
    expect(mine.getAllByText('~ 修改')).toHaveLength(20)

    await user.click(mine.getByRole('button', { name: '加载全部 25 处' }))
    await waitFor(() => expect(mine.getAllByText('~ 修改')).toHaveLength(25))
    expect(mine.getByRole('button', { name: '生效' })).toBeEnabled()
    expect(mine.queryByText(/^先看完全部/)).not.toBeInTheDocument()
  })

  it('words a 403 from confirming plainly and stops offering the buttons', async () => {
    server.use(http.post('*/api/v1/books/:bookId/changes/:csId/confirm', () => apiError('forbidden')))
    const { user } = renderApp(path)
    await screen.findByText(MINE)
    await user.click(within(entry(MINE)).getByRole('button', { name: '生效' }))
    expect(await within(entry(MINE)).findByRole('alert')).toHaveTextContent('只有你本人能让这组生效或丢弃。')
    expect(within(entry(MINE)).queryByRole('button', { name: '生效' })).not.toBeInTheDocument()
  })

  it('leads from the 提醒 to the held groups, and from 动态 to the comparison with the 定稿', async () => {
    expect(
      attentionPath({
        kind: 'held_change_set',
        target: { book_id: SAMPLE.bookId, type: 'change_set', id: SAMPLE_CHANGES.heldMine },
        subject: null,
        date: null,
        actor_member_id: SAMPLE.members.me,
      }),
    ).toBe(`${routes.activity(SAMPLE.bookId)}#held`)

    renderApp(`${path}#held`)
    expect(await screen.findByRole('region', { name: '等确认' })).toHaveAttribute('id', 'held')
    expect(screen.getByRole('link', { name: '和定稿比一比' })).toHaveAttribute(
      'href',
      routes.compare(SAMPLE.bookId, { from: SAMPLE_HISTORY.snapshots.final }),
    )
  })
})
