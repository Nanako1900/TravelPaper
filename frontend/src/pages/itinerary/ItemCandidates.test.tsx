import { screen, waitFor, within } from '@testing-library/react'
import { http } from 'msw'
import { describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { formatMonthDay } from '@/lib/time'
import { db } from '@/mocks/db'
import { SAMPLE_CANDIDATES as C } from '@/mocks/fixtures/sampleCandidates'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { api, apiError } from '@/mocks/http'
import { server } from '@/mocks/server'
import { renderApp } from '@/test/render'
import { tripDay } from '@/test/sampleData'

const B = SAMPLE.bookId
const stay = () => {
  const item = db.items.find((i) => i.id === C.stayItem)
  if (!item) throw new Error('fixture undecided stay')
  return item
}
const stayPath = () => routes.item(B, stay().date, C.stayItem)

describe('an item still being decided', () => {
  it('says so on the timeline: 待定, how many options, and by when', async () => {
    renderApp(routes.day(B, tripDay(3)))
    const row = await screen.findByRole('button', { name: /最后一晚住哪/ })
    expect(
      within(row).getByText(`待定 · 3 个备选 · ${formatMonthDay(stay().decide_by ?? '')}前决定`),
    ).toBeInTheDocument()
  })

  it('compares the options side by side in the detail, each with its facts and source', async () => {
    renderApp(stayPath())
    expect(await screen.findByRole('heading', { level: 1, name: '最后一晚住哪' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: '还在选：3 个备选' })).toBeInTheDocument()
    const list = screen.getByRole('list', { name: '各个备选' })
    const cards = within(list).getAllByRole('listitem')
    expect(cards).toHaveLength(3)
    const inn = within(list).getByRole('listitem', { name: /星光旅店/ })
    expect(within(inn).getByText('星原站前通 8 号')).toBeInTheDocument()
    expect(within(inn).getByText(/每人/)).toBeInTheDocument()
    expect(within(inn).getByRole('link', { name: '官网' })).toHaveAttribute('href', 'https://example.org/starlight-inn')
    // A picture from the inn's site names its source; our own picture of the cabin says nothing.
    expect(await within(inn).findByRole('link', { name: '星光旅店官网' })).toBeInTheDocument()
    const cabin = within(list).getByRole('listitem', { name: /湖畔小木屋/ })
    expect(await within(cabin).findByRole('img', { name: '湖畔小木屋的图片' })).toBeInTheDocument()
    expect(cabin.querySelector('figcaption')).toBeNull()
    // No address yet: said plainly, never a blank.
    const stayOn = within(list).getByRole('listitem', { name: /继续住星原山庄/ })
    expect(within(stayOn).getByText('还没有估价')).toBeInTheDocument()
  })

  it('定下这家 at once, then 改选 another and 撤回决定, each with If-Match', async () => {
    const versions: (string | null)[] = []
    server.events.on('request:start', ({ request }) => {
      if (new URL(request.url).pathname.endsWith('/choice')) versions.push(request.headers.get('If-Match'))
    })
    const { user } = renderApp(stayPath())
    await screen.findByRole('heading', { name: '还在选：3 个备选' })
    const before = stay().version
    await user.click(screen.getByRole('button', { name: '定下这家：湖畔小木屋' }))
    expect(await screen.findByRole('heading', { level: 1, name: '湖畔小木屋' })).toBeInTheDocument()
    expect(await screen.findByText('已定下：湖畔小木屋')).toBeInTheDocument()
    await waitFor(() => expect(stay().chosen_candidate_id).toBe(C.cabin))
    expect(stay().undecided).toBe(false)
    expect(screen.getByRole('heading', { name: '从 3 个备选里定下的' })).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: '看另外 2 个备选' }))
    await user.click(screen.getByRole('button', { name: '改选这个：星光旅店' }))
    expect(await screen.findByRole('heading', { level: 1, name: '星光旅店' })).toBeInTheDocument()
    await waitFor(() => expect(stay().chosen_candidate_id).toBe(C.starInn))

    await user.click(screen.getByRole('button', { name: '撤回决定' }))
    expect(await screen.findByRole('heading', { level: 1, name: '最后一晚住哪' })).toBeInTheDocument()
    await waitFor(() => expect(stay().undecided).toBe(true))
    expect(stay().candidates?.map((c) => c.id)).toEqual([C.cabin, C.starInn, C.stayOn])
    expect(versions).toEqual([`"${before}"`, `"${before + 1}"`, `"${before + 2}"`])
    server.events.removeAllListeners()
  })

  it('puts the options back and shows the latest when someone else changed the item first', async () => {
    const { user } = renderApp(stayPath())
    await screen.findByRole('heading', { name: '还在选：3 个备选' })
    Object.assign(stay(), {
      version: stay().version + 1,
      updated_by_member_id: SAMPLE.members.he,
      title: '最后一晚住哪呢',
    })
    await user.click(screen.getByRole('button', { name: '定下这家：星光旅店' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('小禾刚改过这一项')
    // Rolled back, then the server's current item.
    expect(await screen.findByRole('heading', { level: 1, name: '最后一晚住哪呢' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: '还在选：3 个备选' })).toBeInTheDocument()
    expect(stay().undecided).toBe(true)
  })

  it('rolls back when the server refuses, and says why in plain words', async () => {
    server.use(
      http.put(api('/books/:bookId/items/:itemId/choice'), () =>
        apiError('rule_violation', { rule: 'candidate_limit' }),
      ),
    )
    const { user } = renderApp(stayPath())
    await screen.findByRole('heading', { name: '还在选：3 个备选' })
    await user.click(screen.getByRole('button', { name: '定下这家：湖畔小木屋' }))
    expect(await screen.findByText('备选最少 2 个、最多 6 个。')).toBeInTheDocument()
    expect(screen.getByRole('heading', { level: 1, name: '最后一晚住哪' })).toBeInTheDocument()
  })

  it('shows a chosen one as itself, the others folded away', async () => {
    const ramen = db.items.find((i) => i.id === C.ramenItem)
    if (!ramen) throw new Error('fixture ramen')
    renderApp(routes.item(B, ramen.date, ramen.id))
    expect(await screen.findByRole('heading', { level: 1, name: '雾川拉面' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: '从 2 个备选里定下的' })).toBeInTheDocument()
    expect(screen.queryByRole('list', { name: '各个备选' })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: '看另外 1 个备选' })).toBeInTheDocument()
  })

  it('offers no choosing in an archived book', async () => {
    const book = db.books[0]
    if (book) book.archived = true
    renderApp(stayPath())
    await screen.findByRole('heading', { name: '还在选：3 个备选' })
    expect(screen.queryByRole('button', { name: /定下这家/ })).not.toBeInTheDocument()
  })
})
