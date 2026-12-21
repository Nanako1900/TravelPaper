import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { formatDayLabel } from '@/lib/time'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { server } from '@/mocks/server'
import { renderApp } from '@/test/render'
import { dbItem, editedByOther, tripDay } from '@/test/sampleData'
import { setViewport } from '@/test/viewport'
import { timelineTitles } from './testUtils'

const dayPath = (n: number) => routes.day(SAMPLE.bookId, tripDay(n))

/** A row opens the item's detail (a page of its own on a phone); 编辑 opens the editor over it. */
async function openItem(user: ReturnType<typeof renderApp>['user'], title: string) {
  await user.click(await screen.findByRole('button', { name: new RegExp(title) }))
  await screen.findByRole('heading', { level: 1, name: title })
  await user.click(screen.getByRole('button', { name: '编辑' }))
  return screen.findByRole('dialog', { name: '改这一条' })
}

/** The day's titles in their stored order (the timeline is behind the detail on a phone). */
function storedTitles(date: string): string[] {
  return db.items
    .filter((i) => i.date === date)
    .sort((a, b) => a.sort.localeCompare(b.sort))
    .map((i) => i.title)
}

describe('ItineraryPage — editing an item', () => {
  it('saves a new title with If-Match, closes the sheet, and undoes it', async () => {
    const seen: (string | null)[] = []
    server.events.on('request:start', ({ request }) => {
      if (request.method === 'PATCH') seen.push(request.headers.get('If-Match'))
    })
    const { user } = renderApp(dayPath(0))
    const sheet = await openItem(user, '老街散步')
    const title = within(sheet).getByRole('textbox', { name: '做什么' })
    expect(title).toHaveValue('老街散步')
    await user.clear(title)
    await user.type(title, '老街夜游')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))

    // Back on the detail, which shows the new title.
    expect(await screen.findByRole('heading', { level: 1, name: '老街夜游' })).toBeInTheDocument()
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(screen.getByText('已保存')).toBeInTheDocument()
    expect(seen).toEqual(['"1"'])
    expect(dbItem('老街夜游').version).toBe(2)

    await user.click(screen.getByRole('button', { name: '撤回' }))
    expect(await screen.findByRole('heading', { level: 1, name: '老街散步' })).toBeInTheDocument()
    server.events.removeAllListeners()
  })

  it('changes the time kind, place, who goes and the switches', async () => {
    const { user } = renderApp(dayPath(0))
    const sheet = await openItem(user, '老街散步')
    await user.click(within(sheet).getByRole('radio', { name: '起止' }))
    fireEvent.change(within(sheet).getByLabelText('开始'), { target: { value: '17:00' } })
    fireEvent.change(within(sheet).getByLabelText('结束'), { target: { value: '18:30' } })
    await user.type(within(sheet).getByRole('textbox', { name: '地址' }), '雾川 1-2')
    await user.click(within(sheet).getByRole('checkbox', { name: '团团' }))
    await user.click(within(sheet).getByRole('switch', { name: '重点' }))
    await user.click(within(sheet).getByRole('button', { name: '保存' }))

    // The detail says who goes and when.
    expect(await screen.findByText('只有 阿树、小禾 去')).toBeInTheDocument()
    expect(screen.getByText(/17:00–18:30/)).toBeInTheDocument()
    const item = dbItem('老街散步')
    expect(item.time).toEqual({ kind: 'range', start: '17:00', end: '18:30' })
    expect(item.place?.address).toBe('雾川 1-2')
    expect(item.participant_ids).toEqual([SAMPLE.members.me, SAMPLE.members.he])
    expect(item.highlight).toBe(true)
  })

  it('validates the form in Chinese, linked to the field', async () => {
    const { user } = renderApp(dayPath(0))
    const sheet = await openItem(user, '老街散步')
    await user.clear(within(sheet).getByRole('textbox', { name: '做什么' }))
    const link = within(sheet).getByRole('textbox', { name: 'Google 地图链接' })
    await user.clear(link)
    await user.type(link, 'https://evil.example/x')
    await user.click(within(sheet).getByRole('radio', { name: '时段' }))
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    expect(await within(sheet).findByText('写一下做什么')).toBeInTheDocument()
    expect(within(sheet).getByText('这不是 Google 地图的链接')).toBeInTheDocument()
    expect(within(sheet).getByText('写一下时段')).toBeInTheDocument()
    expect(within(sheet).getByRole('textbox', { name: '做什么' })).toHaveAccessibleDescription('写一下做什么')
    expect(dbItem('老街散步').version).toBe(1)
  })

  it('shows the other version on a conflict and can keep mine', async () => {
    const { user } = renderApp(dayPath(0))
    const sheet = await openItem(user, '老街散步')
    editedByOther('老街散步', { title: '老街和码头', time: { kind: 'exact', start: '17:30' } })
    const title = within(sheet).getByRole('textbox', { name: '做什么' })
    await user.clear(title)
    await user.type(title, '老街夜游')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))

    const alert = await within(sheet).findByRole('alert')
    expect(alert).toHaveTextContent('小禾刚改过这条')
    expect(alert).toHaveTextContent('17:30 老街和码头')
    await user.click(within(alert).getByRole('button', { name: '还是用我的' }))
    expect(await screen.findByRole('heading', { level: 1, name: '老街夜游' })).toBeInTheDocument()
    // Only my changed field is sent; their time stays.
    expect(dbItem('老街夜游').time).toEqual({ kind: 'exact', start: '17:30' })
  })

  it('can take the other version instead', async () => {
    const { user } = renderApp(dayPath(0))
    const sheet = await openItem(user, '老街散步')
    editedByOther('老街散步', { title: '老街和码头' })
    await user.type(within(sheet).getByRole('textbox', { name: '备注' }), '带伞')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    const alert = await within(sheet).findByRole('alert')
    await user.click(within(alert).getByRole('button', { name: '用对方的' }))
    expect(within(sheet).queryByRole('alert')).not.toBeInTheDocument()
    expect(within(sheet).getByRole('textbox', { name: '做什么' })).toHaveValue('老街和码头')
    expect(within(sheet).getByRole('textbox', { name: '备注' })).toHaveValue('')
  })
})

describe('ItineraryPage — add, delete, move', () => {
  it('adds an item at the end of the day, then undoes it', async () => {
    const { user } = renderApp(dayPath(0))
    await user.click(await screen.findByRole('button', { name: '加一项' }))
    const sheet = await screen.findByRole('dialog', { name: '加一项' })
    await user.type(within(sheet).getByRole('textbox', { name: '做什么' }), '便利店买水')
    await user.click(within(sheet).getByRole('radio', { name: '具体时刻' }))
    fireEvent.change(within(sheet).getByLabelText('时刻'), { target: { value: '21:00' } })
    await user.click(within(sheet).getByRole('button', { name: '加上' }))

    await waitFor(() => expect(timelineTitles().at(-1)).toContain('便利店买水'))
    expect(screen.getByText('已加上')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(screen.queryByRole('button', { name: /便利店买水/ })).not.toBeInTheDocument())
    expect(db.items.some((i) => i.title === '便利店买水')).toBe(false)
  })

  it('places a new timed item by its time and an untimed one last', async () => {
    const { user } = renderApp(dayPath(0))
    await user.click(await screen.findByRole('button', { name: '加一项' }))
    let sheet = await screen.findByRole('dialog', { name: '加一项' })
    await user.type(within(sheet).getByRole('textbox', { name: '做什么' }), '放行李')
    await user.click(within(sheet).getByRole('radio', { name: '具体时刻' }))
    fireEvent.change(within(sheet).getByLabelText('时刻'), { target: { value: '16:00' } })
    await user.click(within(sheet).getByRole('button', { name: '加上' }))
    await waitFor(() => expect(timelineTitles()[2]).toContain('放行李'))

    await user.click(screen.getByRole('button', { name: '加一项' }))
    sheet = await screen.findByRole('dialog', { name: '加一项' })
    await user.type(within(sheet).getByRole('textbox', { name: '做什么' }), '散步回去')
    await user.click(within(sheet).getByRole('button', { name: '加上' }))
    await waitFor(() => expect(timelineTitles().at(-1)).toContain('散步回去'))
    // Change sets from the web carry no sentence (summary is null).
    expect(db.changeSets[0]?.summary).toBeNull()
  })

  it('deletes an item and brings it back with 撤回', async () => {
    const { user } = renderApp(dayPath(0))
    const sheet = await openItem(user, '老街散步')
    await user.click(within(sheet).getByRole('button', { name: '删掉这一条' }))
    await waitFor(() => expect(screen.queryByRole('button', { name: /老街散步/ })).not.toBeInTheDocument())
    // The item leaves the timeline before the 撤回 note is drawn, so wait for the note.
    expect(await screen.findByText('已删掉')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '撤回' }))
    expect(await screen.findByRole('button', { name: /老街散步/ })).toBeInTheDocument()
  })

  it('moves an item down and up with buttons, and undoes a move', async () => {
    const { user } = renderApp(dayPath(0))
    const sheet = await openItem(user, '到雾川站')
    const day = tripDay(0)
    expect(within(sheet).getByRole('button', { name: '上移' })).toBeDisabled()
    await user.click(within(sheet).getByRole('button', { name: '下移' }))
    await waitFor(() => expect(storedTitles(day)[1]).toBe('到雾川站'))
    expect(storedTitles(day)[0]).toBe('入住河畔旅舍')

    await waitFor(() => expect(within(sheet).getByRole('button', { name: '上移' })).toBeEnabled())
    await user.click(within(sheet).getByRole('button', { name: '上移' }))
    await waitFor(() => expect(storedTitles(day)[0]).toBe('到雾川站'))
    await waitFor(() => expect(within(sheet).getByRole('button', { name: '下移' })).toBeEnabled())
    await user.click(within(sheet).getByRole('button', { name: '下移' }))
    await waitFor(() => expect(storedTitles(day)[1]).toBe('到雾川站'))
    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(storedTitles(day)[0]).toBe('到雾川站'))
    // Back on the day, the timeline agrees.
    await user.click(screen.getByRole('link', { name: '返回这一天' }))
    await waitFor(() => expect(timelineTitles()[0]).toContain('到雾川站'))
  })

  it('moves an item to another day from the keyboard', async () => {
    const { user } = renderApp(dayPath(0))
    const sheet = await openItem(user, '老街散步')
    await user.selectOptions(within(sheet).getByRole('combobox', { name: '挪到另一天' }), formatDayLabel(tripDay(1)))
    within(sheet).getByRole('button', { name: '挪过去' }).focus()
    await user.keyboard('{Enter}')

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(screen.queryByRole('button', { name: /老街散步/ })).not.toBeInTheDocument()
    expect(screen.getByText(`已挪到 ${formatDayLabel(tripDay(1))}`)).toBeInTheDocument()
    const moved = dbItem('老街散步')
    expect(moved.date).toBe(tripDay(1))
    // After that day's last item.
    const day1 = db.items.filter((i) => i.date === tripDay(1)).sort((a, b) => a.sort.localeCompare(b.sort))
    expect(day1.at(-1)?.id).toBe(moved.id)
  })

  it('shows a conflict when deleting something someone just changed', async () => {
    const { user } = renderApp(dayPath(0))
    const sheet = await openItem(user, '老街散步')
    editedByOther('老街散步', { title: '老街和码头' })
    await user.click(within(sheet).getByRole('button', { name: '删掉这一条' }))
    const alert = await within(sheet).findByRole('alert')
    expect(alert).toHaveTextContent('老街和码头')
    await user.click(within(alert).getByRole('button', { name: '还是删掉' }))
    await waitFor(() => expect(db.items.some((i) => i.title === '老街和码头')).toBe(false))
  })
})

describe('ItineraryPage — wide screens', () => {
  it('shows the selected item in a right-hand column instead of a sheet', async () => {
    setViewport(1280)
    const { user } = renderApp(dayPath(0))
    expect(await screen.findByText('点左边的一条，在这里看详情和修改。')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: /老街散步/ }))
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    // The detail first, beside the day (the timeline stays, with the row marked).
    const panel = await screen.findByRole('complementary', { name: '老街散步' })
    expect(within(panel).getByRole('article', { name: '老街散步 的详情' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /老街散步/, current: true })).toBeInTheDocument()
    await user.click(within(panel).getByRole('button', { name: '编辑 老街散步' }))
    const editor = await screen.findByRole('complementary', { name: '改这一条' })
    const title = within(editor).getByRole('textbox', { name: '做什么' })
    await user.clear(title)
    await user.type(title, '老街夜游')
    await user.click(within(editor).getByRole('button', { name: '保存' }))
    // Saved; the panel goes back to the same item's detail.
    const after = await screen.findByRole('complementary', { name: '老街夜游' })
    expect(within(after).getByRole('heading', { name: '老街夜游' })).toBeInTheDocument()
    expect(within(after).queryByRole('textbox', { name: '做什么' })).not.toBeInTheDocument()
  })
})
