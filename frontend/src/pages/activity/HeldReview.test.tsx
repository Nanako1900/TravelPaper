import { screen, waitFor, within } from '@testing-library/react'
import { delay, HttpResponse, http } from 'msw'
import { describe, expect, it } from 'vitest'
import type { SkippedOp } from '@/api/history.types'
import type { ChangeSet, Item } from '@/api/types'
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

/** Answer 生效 like the server: the group stops being held, whatever was skipped. `reasons[i]` skips operation i. */
function answerConfirm(status: ChangeSet['status'], reasons: SkippedOp['reason'][]) {
  server.use(
    http.post('*/api/v1/books/:bookId/changes/:csId/confirm', ({ params }) => {
      const cs = db.changeSets.find((c) => c.id === params.csId)
      if (!cs) return apiError('not_found')
      const proposed = withOps(cs)
      const skipped = reasons.map((reason, i) => ({ op_id: `${cs.id}-${i}`, outcome: 'skipped', reason }))
      if (status === 'applied') {
        db.ops.set(cs.id, (db.held.get(cs.id) ?? []).slice(reasons.length))
        cs.op_count -= reasons.length
      }
      cs.status = status
      const body = { ...proposed, status, op_count: cs.op_count, skipped }
      return HttpResponse.json(body, { headers: { 'X-Change-Set': cs.id } })
    }),
  )
}

/** Text in the toast only: 已丢弃 is also a tag in the feed. */
const inToast = { selector: '[role="status"] span' }

/** 阿树's group is the only one waiting, so deciding it empties the list. */
function onlyMineHeld() {
  db.changeSets = db.changeSets.filter((c) => c.id !== SAMPLE_CHANGES.heldHe)
}

/** The held list comes back before the rest of the book, as it does from a real server. */
function slowFeed() {
  server.use(
    http.get('*/api/v1/books/:bookId/changes', async ({ request }) => {
      if (!new URL(request.url).searchParams.has('status')) await delay(150)
      return undefined
    }),
  )
}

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
    answerConfirm('discarded', ['settled', 'changed_since'])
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
    answerConfirm('applied', ['anchor_missing'])
    const { user } = renderApp(path)
    await screen.findByText(MINE)
    await user.click(within(entry(MINE)).getByRole('button', { name: '生效' }))
    const held = await screen.findByRole('region', { name: '等确认' })
    expect(await within(held).findByText(/早市（原来放在它前面的那一项已经移走或删掉）/)).toBeInTheDocument()
  })

  it('still says what was skipped when that was the only group and its only operation', async () => {
    onlyMineHeld()
    slowFeed()
    const cs = db.changeSets.find((c) => c.id === SAMPLE_CHANGES.heldMine)
    if (!cs) throw new Error('fixture')
    db.held.set(cs.id, (db.held.get(cs.id) ?? []).slice(0, 1))
    cs.op_count = 1
    answerConfirm('discarded', ['anchor_missing'])
    const { user } = renderApp(path)
    await screen.findByText(MINE)
    await user.click(screen.getByRole('button', { name: '生效' }))
    expect(await screen.findByText('一处都没生效：这期间都有人改过', inToast)).toBeInTheDocument()
    await waitFor(() => expect(screen.queryByRole('button', { name: '生效' })).not.toBeInTheDocument())
    const held = screen.getByRole('region', { name: '等确认' })
    expect(within(held).getByText(/早市（原来放在它前面的那一项已经移走或删掉）/)).toBeInTheDocument()
  })

  it('still says what was skipped, and how the undo went, when the rest took effect and the list is empty', async () => {
    onlyMineHeld()
    slowFeed()
    const { user } = renderApp(path)
    await screen.findByText(MINE)
    const market = item(17) as Item
    put('items', market.id, { ...market, note: '小禾改的', version: market.version + 1 })
    await user.click(screen.getByRole('button', { name: '生效' }))
    expect(await screen.findByText('生效了 1 处，跳过了 1 处', inToast)).toBeInTheDocument()
    await waitFor(() => expect(screen.queryByRole('button', { name: '生效' })).not.toBeInTheDocument())
    const held = screen.getByRole('region', { name: '等确认' })
    expect(within(held).getByText('生效了 1 处。跳过了 1 处，因为这期间有人改过：早市')).toBeInTheDocument()

    const toast = screen.getByText('生效了 1 处，跳过了 1 处').closest('[role="status"]') as HTMLElement
    await user.click(within(toast).getByRole('button', { name: '撤回' }))
    expect(await within(toast).findByText('已撤回')).toBeInTheDocument()
    expect(item(19)).toBeDefined()
  })

  it.each([
    ['生效', '已生效'],
    ['丢弃', '已丢弃'],
  ])('shows the result of %s when the list empties because of it', async (button, message) => {
    onlyMineHeld()
    slowFeed()
    const { user } = renderApp(path)
    await screen.findByText(MINE)
    await user.click(screen.getByRole('button', { name: button }))
    expect(await screen.findByText(message, inToast)).toBeInTheDocument()
    await waitFor(() => expect(screen.queryByRole('region', { name: '等确认' })).not.toBeInTheDocument())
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
