import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { renderApp } from '@/test/render'

const path = routes.settings(SAMPLE.bookId)
const member = (id: string) => db.members.find((m) => m.id === id)
const people = () => screen.getByRole('region', { name: '同行人' })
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
    const tuan = member(SAMPLE.members.tuan)
    if (tuan)
      tuan.pending_removal = { requested_by_member_id: SAMPLE.members.he, requested_at: new Date().toISOString() }
    renderApp(path)
    expect(
      await within(await screen.findByRole('region', { name: '同行人' })).findByText('小禾想把团团移出这本书'),
    ).toBeInTheDocument()
    expect(within(row('团团')).queryByRole('button', { name: '撤销' })).not.toBeInTheDocument()
  })

  it('leaves the book after a warning about unsettled money', async () => {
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
  })
})
