import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { lastBook, rememberLastBook } from '@/lib/lastBook'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { renderApp } from '@/test/render'

const path = routes.settings(SAMPLE.bookId)
const member = (id: string) => db.members.find((m) => m.id === id)
const people = () => screen.getByRole('region', { name: '同行人' })
/** 团团 logs in: a claimed account, so removing it needs a second yes. */
const claim = (id: string) => {
  const m = member(id)
  if (m) m.claimed = true
}
const row = (name: string) => {
  const li = within(people()).getAllByText(name)[0]?.closest('li')
  if (!li) throw new Error(`no row ${name}`)
  return li
}

describe('这本书 — 同行人', () => {
  it('adds a name, and undoes it', async () => {
    const { user } = renderApp(path)
    await user.type(await screen.findByRole('textbox', { name: '新同行人的名字' }), '小满')
    await user.click(screen.getByRole('button', { name: '加一个名字' }))
    expect(await within(people()).findByText('小满')).toBeInTheDocument()
    expect(db.members.some((m) => m.name === '小满' && !m.claimed)).toBe(true)

    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(db.members.some((m) => m.name === '小满')).toBe(false))
  })

  it('checks the name before sending', async () => {
    const { user } = renderApp(path)
    await screen.findByRole('textbox', { name: '新同行人的名字' })
    await user.click(screen.getByRole('button', { name: '加一个名字' }))
    expect(await screen.findByText('写一个名字')).toBeInTheDocument()
  })

  it('renames a member in a sheet', async () => {
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '改「团团」的名字' }))
    const sheet = await screen.findByRole('dialog', { name: '改名字' })
    const input = within(sheet).getByRole('textbox', { name: '名字' })
    await user.clear(input)
    await user.type(input, '团团妈妈')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(member(SAMPLE.members.tuan)?.name).toBe('团团妈妈')
  })

  it('asks for a second yes to remove someone; I cannot approve my own request; it can be cancelled', async () => {
    claim(SAMPLE.members.tuan)
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '把「团团」移出' }))
    const sheet = await screen.findByRole('dialog', { name: '把团团移出这本书？' })
    await user.click(within(sheet).getByRole('button', { name: '发起移出' }))
    expect(await within(people()).findByText('你想把团团移出这本书，等另一位同行人同意')).toBeInTheDocument()
    expect(member(SAMPLE.members.tuan)?.pending_removal?.requested_by_member_id).toBe(SAMPLE.members.me)
    expect(within(row('团团')).queryByRole('button', { name: '同意移出' })).not.toBeInTheDocument()

    await user.click(within(row('团团')).getByRole('button', { name: '撤销' }))
    await waitFor(() => expect(member(SAMPLE.members.tuan)?.pending_removal).toBeNull())
  })

  it("approves someone else's request to remove a member", async () => {
    claim(SAMPLE.members.tuan)
    const tuan = member(SAMPLE.members.tuan)
    if (tuan)
      tuan.pending_removal = { requested_by_member_id: SAMPLE.members.he, requested_at: new Date().toISOString() }
    const { user } = renderApp(path)
    expect(
      await within(await screen.findByRole('region', { name: '同行人' })).findByText('小禾想把团团移出这本书'),
    ).toBeInTheDocument()
    await user.click(within(row('团团')).getByRole('button', { name: '同意移出' }))
    expect(await within(people()).findByText('团团 · 已移出')).toBeInTheDocument()
    expect(member(SAMPLE.members.tuan)?.status).toBe('removed')
  })

  it('disables removing an account when fewer than two other accounts would be left to say yes', async () => {
    renderApp(path)
    const he = await screen.findByRole('button', { name: '把「小禾」移出' })
    expect(he).toBeDisabled()
    expect(he).toHaveAccessibleDescription(/至少还要有两个已登录的账号/)
    // 团团 has no account, so 阿树 and 小禾 still count: removable.
    expect(screen.getByRole('button', { name: '把「团团」移出' })).toBeEnabled()
  })

  it('only the person who asked can take a removal request back', async () => {
    claim(SAMPLE.members.tuan)
    const tuan = member(SAMPLE.members.tuan)
    if (tuan)
      tuan.pending_removal = { requested_by_member_id: SAMPLE.members.he, requested_at: new Date().toISOString() }
    renderApp(path)
    expect(
      await within(await screen.findByRole('region', { name: '同行人' })).findByText('小禾想把团团移出这本书'),
    ).toBeInTheDocument()
    expect(within(row('团团')).queryByRole('button', { name: '撤销' })).not.toBeInTheDocument()
  })

  it('removes a name nobody has claimed at once, without a second yes, and undoes it (openapi 0.7.0)', async () => {
    // Only 阿树 has an account left: no floor for an unclaimed name.
    const xiaohe = member(SAMPLE.members.he)
    if (xiaohe) xiaohe.status = 'left'
    const { user } = renderApp(path)
    const remove = await screen.findByRole('button', { name: '把「团团」移出' })
    expect(remove).toBeEnabled()
    await user.click(remove)
    const sheet = await screen.findByRole('dialog', { name: '把团团移出这本书？' })
    expect(within(sheet).getByText(/还没登录的名字可以直接移出，不用别人同意/)).toBeInTheDocument()
    await user.click(within(sheet).getByRole('button', { name: '移出' }))
    expect(await screen.findByText('已把团团移出')).toBeInTheDocument()
    expect(await within(people()).findByText('团团 · 已移出')).toBeInTheDocument()
    expect(member(SAMPLE.members.tuan)).toMatchObject({ status: 'removed', pending_removal: null })

    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(member(SAMPLE.members.tuan)?.status).toBe('active'))
  })

  it('checks a name the way the server does: emoji yes, hidden controls no', async () => {
    const { user } = renderApp(path)
    const input = await screen.findByRole('textbox', { name: '新同行人的名字' })
    // A zero-width space hidden in the name.
    await user.click(input)
    await user.paste('小\u200b满')
    await user.click(screen.getByRole('button', { name: '加一个名字' }))
    expect(await screen.findByText('名字里不能有换行、制表符或看不见的控制字符')).toBeInTheDocument()
    await user.clear(input)
    await user.paste('  小满❤️  ')
    await user.click(screen.getByRole('button', { name: '加一个名字' }))
    expect(await within(people()).findByText('小满❤️')).toBeInTheDocument()
    expect(db.members.some((m) => m.name === '小满❤️')).toBe(true)
  })

  it('warns the last one with an account that leaving deletes the book, which they can restore', async () => {
    const xiaohe = member(SAMPLE.members.he)
    if (xiaohe) xiaohe.status = 'left'
    const at = new Date().toISOString()
    db.transfers.push({
      id: 't-mine',
      book_id: SAMPLE.bookId,
      version: 1,
      created_at: at,
      updated_at: at,
      updated_by_member_id: SAMPLE.members.me,
      from_member_id: SAMPLE.members.me,
      to_member_id: SAMPLE.members.he,
      amount: { amount: 100, currency: 'CNY' },
      status: 'sent',
    })
    const { user, router } = renderApp(path)
    await user.click(
      await within(await screen.findByRole('region', { name: '同行人' })).findByRole('button', { name: '退出这本书' }),
    )
    const sheet = await screen.findByRole('dialog', { name: '退出这本书？' })
    expect(within(sheet).getByText(/你是书里最后一个登录过的人。退出后这本书会被删除/)).toBeInTheDocument()
    // Nothing to take back from a deleted book: no promise of it.
    expect(within(sheet).queryByText(/你标了已转/)).not.toBeInTheDocument()
    await user.click(within(sheet).getByRole('button', { name: '退出' }))
    await waitFor(() => expect(router.state.location.pathname).toBe('/'))
    expect(await screen.findByText('你已经退出，这本书已删除，7 天内可以恢复')).toBeInTheDocument()
    expect(db.books[0]?.deleted_at).toBeTruthy()

    const deleted = await screen.findByRole('region', { name: '最近删除' })
    await user.click(within(deleted).getByRole('button', { name: '恢复《示例之旅》' }))
    await waitFor(() => expect(db.books[0]?.deleted_at).toBeNull())
    expect(member(SAMPLE.members.me)?.status).toBe('active')
  })

  it('after leaving, lets me take back my own 已转 nobody has confirmed, from 我的旅书', async () => {
    const at = new Date().toISOString()
    const mark = (id: string) => ({
      id,
      book_id: SAMPLE.bookId,
      version: 1,
      created_at: at,
      updated_at: at,
      updated_by_member_id: SAMPLE.members.me,
      from_member_id: SAMPLE.members.me,
      to_member_id: SAMPLE.members.he,
      amount: { amount: 10000, currency: 'CNY' },
      status: 'sent' as const,
    })
    db.transfers.push(mark('t-1'), mark('t-2'))
    db.transferMarks.set('t-1', { marker: SAMPLE.members.me, oneStep: false })
    db.transferMarks.set('t-2', { marker: SAMPLE.members.me, oneStep: false })
    const { user, router } = renderApp(path)
    await user.click(
      await within(await screen.findByRole('region', { name: '同行人' })).findByRole('button', { name: '退出这本书' }),
    )
    const sheet = await screen.findByRole('dialog', { name: '退出这本书？' })
    expect(await within(sheet).findByText(/你标了已转、对方还没确认的有 2 笔/)).toBeInTheDocument()
    await user.click(within(sheet).getByRole('button', { name: '退出' }))
    await waitFor(() => expect(router.state.location.pathname).toBe('/'))

    const left = await screen.findByRole('region', { name: '刚退出的《示例之旅》' })
    const buttons = within(left).getAllByRole('button', { name: '撤回转给小禾的已转' })
    await user.click(buttons[0] as HTMLElement)
    expect(await within(left).findByText('已撤回')).toBeInTheDocument()
    expect(db.transfers.map((t) => t.id)).toEqual(['t-2'])
    // Meanwhile 小禾 confirmed the other one: for someone who left that is a 404, said as "already handled".
    const second = db.transfers[0]
    if (second) Object.assign(second, { status: 'confirmed', version: 2 })
    await user.click(within(left).getByRole('button', { name: '撤回转给小禾的已转' }))
    expect(await within(left).findByText('已经处理过了：对方确认了，或已经撤回')).toBeInTheDocument()
    expect(screen.queryByText('找不到这条内容，可能已经被删掉了。')).not.toBeInTheDocument()
  })

  it.each([routes.ledger(SAMPLE.bookId), routes.settings(SAMPLE.bookId), routes.today(SAMPLE.bookId)])(
    'sends someone who left the book from %s to 我的旅书 (every answer is 404), not to a spinner',
    async (page) => {
      rememberLastBook(SAMPLE.bookId)
      const me = member(SAMPLE.members.me)
      if (me) me.status = 'left'
      const { router } = renderApp(page)
      await waitFor(() => expect(router.state.location.pathname).toBe('/'))
      expect(await screen.findByRole('heading', { name: '我的旅书' })).toBeInTheDocument()
      expect(await screen.findByText(/还没有旅书/)).toBeInTheDocument()
      expect(lastBook()).toBeNull()
    },
  )

  it('leaves the book after a warning about unsettled money', async () => {
    rememberLastBook(SAMPLE.bookId)
    const { user, router } = renderApp(path)
    await user.click(
      await within(await screen.findByRole('region', { name: '同行人' })).findByRole('button', { name: '退出这本书' }),
    )
    const sheet = await screen.findByRole('dialog', { name: '退出这本书？' })
    expect(await within(sheet).findByText(/你还有没结清的账：你还欠大家/)).toBeInTheDocument()
    await user.click(within(sheet).getByRole('button', { name: '退出' }))
    await waitFor(() => expect(router.state.location.pathname).toBe('/'))
    expect(member(SAMPLE.members.me)?.status).toBe('left')
    expect(await screen.findByText(/还没有旅书/)).toBeInTheDocument()
    // The app does not reopen a book I left at the next launch.
    expect(lastBook()).toBeNull()
  })
})
