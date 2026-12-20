import { screen, waitFor, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { server } from '@/mocks/server'
import { renderApp } from '@/test/render'
import { tripDay } from '@/test/sampleData'

const mine = (n: number) => db.journals.find((j) => j.date === tripDay(n) && j.member_id === SAMPLE.members.me)

describe('JournalPage', () => {
  it('names the entry of someone who has left (the overview lists active members only)', async () => {
    const he = db.members.find((m) => m.id === SAMPLE.members.he)
    if (he) he.status = 'left'
    renderApp(routes.journal(SAMPLE.bookId, tripDay(0)))
    expect(await screen.findByRole('article', { name: '小禾的手记' })).toHaveTextContent('车晚了十分钟')
  })

  it("shows everyone else's entry read-only and only my own box to write in", async () => {
    renderApp(routes.journal(SAMPLE.bookId, tripDay(0)))
    const box = await screen.findByLabelText('我的手记')
    expect(box).toHaveValue('老街比想的安静。**记得**明早早点出门。')
    expect(screen.getAllByRole('textbox')).toHaveLength(1)
    const theirs = screen.getByRole('article', { name: '小禾的手记' })
    expect(theirs).toHaveTextContent('车晚了十分钟')
    expect(within(theirs).queryByRole('textbox')).not.toBeInTheDocument()
    expect(screen.getByText(/^已保存 · /)).toBeInTheDocument()
  })

  it('writes my first entry for a day, says it is saved, then undoes it', async () => {
    const { user } = renderApp(routes.journal(SAMPLE.bookId, tripDay(1)))
    const box = await screen.findByLabelText('我的手记')
    expect(screen.getByText('还没写')).toBeInTheDocument()
    expect(screen.getByText('别人还没写。')).toBeInTheDocument()
    await user.type(box, '竹林很凉快。')
    expect(screen.getByText('有改动，还没保存')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '保存' }))

    expect(await screen.findByText(/^已保存 · /)).toBeInTheDocument()
    expect(mine(1)).toMatchObject({ body_md: '竹林很凉快。', version: 1, member_id: SAMPLE.members.me })
    expect(screen.getByRole('button', { name: '保存' })).toBeDisabled()

    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(mine(1)).toBeUndefined())
    await waitFor(() => expect(screen.getByLabelText('我的手记')).toHaveValue(''))
  })

  it('removes my entry when saved empty', async () => {
    const { user } = renderApp(routes.journal(SAMPLE.bookId, tripDay(0)))
    await user.clear(await screen.findByLabelText('我的手记'))
    await user.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByText('已删掉这段手记')).toBeInTheDocument()
    expect(mine(0)).toBeUndefined()
    // 小禾's entry is untouched.
    expect(db.journals.some((j) => j.date === tripDay(0) && j.member_id === SAMPLE.members.he)).toBe(true)
  })

  it('shows the other version when my entry changed elsewhere, and can keep mine', async () => {
    const { user } = renderApp(routes.journal(SAMPLE.bookId, tripDay(0)))
    const box = await screen.findByLabelText('我的手记')
    // My AI rewrote it meanwhile.
    Object.assign(mine(0) ?? {}, { version: 2, body_md: 'AI 写的一段。' })
    await user.type(box, '再加一句。')
    await user.click(screen.getByRole('button', { name: '保存' }))
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('你刚改过这条')
    expect(alert).toHaveTextContent('AI 写的一段。')
    expect(screen.getByLabelText('我的手记')).toHaveValue('老街比想的安静。**记得**明早早点出门。再加一句。')
    await user.click(within(alert).getByRole('button', { name: '还是用我的' }))
    await waitFor(() => expect(mine(0)?.body_md).toBe('老街比想的安静。**记得**明早早点出门。再加一句。'))
    expect(mine(0)?.version).toBe(3)
  })

  it('can take the other version instead', async () => {
    const { user } = renderApp(routes.journal(SAMPLE.bookId, tripDay(0)))
    const box = await screen.findByLabelText('我的手记')
    Object.assign(mine(0) ?? {}, { version: 2, body_md: 'AI 写的一段。' })
    await user.type(box, '！')
    await user.click(screen.getByRole('button', { name: '保存' }))
    await user.click(within(await screen.findByRole('alert')).getByRole('button', { name: '用对方的' }))
    await waitFor(() => expect(screen.getByLabelText('我的手记')).toHaveValue('AI 写的一段。'))
  })

  it('shows an error with retry, and moves between days', async () => {
    let fail = true
    server.use(
      http.get('*/api/v1/books/:bookId/journal/:date', () =>
        fail
          ? HttpResponse.json({ error: { code: 'internal', message: 'internal', details: {} } }, { status: 500 })
          : undefined,
      ),
    )
    const { user, router } = renderApp(routes.journal(SAMPLE.bookId, tripDay(0)))
    const alert = await screen.findByRole('alert')
    fail = false
    await user.click(within(alert).getByRole('button', { name: '重试' }))
    await screen.findByLabelText('我的手记')
    expect(screen.queryByRole('link', { name: '前一天' })).not.toBeInTheDocument()
    await user.click(screen.getByRole('link', { name: '后一天' }))
    await waitFor(() => expect(router.state.location.pathname).toBe(routes.journal(SAMPLE.bookId, tripDay(1))))
  })

  it('is read-only on an archived book', async () => {
    const book = db.books[0]
    if (!book) throw new Error('fixture')
    book.archived = true
    renderApp(routes.journal(SAMPLE.bookId, tripDay(0)))
    expect(await screen.findByText('车晚了十分钟。河边的晚饭很好吃，老板送了一碟小菜。')).toBeInTheDocument()
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '保存' })).not.toBeInTheDocument()
  })

  it('sends a date outside the trip back to the book', async () => {
    const { router } = renderApp(routes.journal(SAMPLE.bookId, '2001-01-01'))
    await waitFor(() => expect(router.state.location.pathname).toBe(routes.book(SAMPLE.bookId)))
  })
})
