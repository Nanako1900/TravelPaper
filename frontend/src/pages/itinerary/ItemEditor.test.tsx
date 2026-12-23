import { focusManager } from '@tanstack/react-query'
import { act, fireEvent, screen, waitFor, within } from '@testing-library/react'
import { http } from 'msw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Item } from '@/api/types'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { api } from '@/mocks/http'
import { server } from '@/mocks/server'
import { holdResponse } from '@/test/holdResponse'
import { renderApp } from '@/test/render'
import { dbItem, editedByOther, tripDay } from '@/test/sampleData'
import { setViewport } from '@/test/viewport'
import { timelineTitles } from './testUtils'

const LATE = '刚才的改动没有保存，有人先改过。'
const TITLE = '做什么'
const NOTE = '备注'
const PLACE = '地点名字'
const ADDRESS = '地址'
const WALK = '老街散步'
const DINNER = '河边晚饭'
const place = (name: string, address: string | null = null) => ({ name, address, maps_url: null })

type App = ReturnType<typeof renderApp>
type Scope = ReturnType<typeof within>

/** What a person does in one opened editor. */
function hands(user: App['user'], editor: Scope) {
  const box = (label: string) => editor.getByRole('textbox', { name: label })
  const write = async (label: string, text: string) => {
    await user.clear(box(label))
    if (text) await user.type(box(label), text)
  }
  const press = async (name: string) => user.click(await editor.findByRole('button', { name }))
  return { editor, box, write, press }
}

/** On a phone: the item's own page, its editor a sheet over it. */
async function onPhone(title = WALK) {
  const id = dbItem(title).id
  const stored = () => db.items.find((i) => i.id === id) as Item
  const theySave = (patch: Partial<Item>) => editedByOther(stored().title, patch)
  const { user, router } = renderApp(routes.item(SAMPLE.bookId, tripDay(0), id))
  const open = async () => {
    await user.click(await screen.findByRole('button', { name: '编辑' }))
    return hands(user, within(await screen.findByRole('dialog', { name: '改这一条' })))
  }
  return { user, router, stored, theySave, open, ...(await open()) }
}

/** On a wide screen: the day on the left, the editor in the right column. */
async function onWide(title = WALK) {
  setViewport(1280)
  const { user } = renderApp(routes.day(SAMPLE.bookId, tripDay(0)))
  const open = async (name: string) => {
    await user.click(await screen.findByRole('button', { name: new RegExp(name) }))
    await user.click(await screen.findByRole('button', { name: `编辑 ${name}` }))
    return hands(user, within(await screen.findByRole('complementary', { name: '改这一条' })))
  }
  return { user, open, ...(await open(title)) }
}

const closed = () => waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

/** Do `press` in the very moment `text` is drawn in one of `where`: nothing drawn later has happened yet. */
function whenShown(text: string, where: string, press: () => void): Promise<void> {
  return new Promise((resolve) => {
    const seen = new MutationObserver(() => {
      if (![...document.querySelectorAll(where)].some((el) => el.textContent?.includes(text))) return
      seen.disconnect()
      press()
      resolve()
    })
    seen.observe(document.body, { childList: true, subtree: true, characterData: true })
  })
}

/** Everything under way has been drawn. */
const settled = () => act(() => new Promise((resolve) => setTimeout(resolve, 300)))

/** Back in the tab after a minute: the day is read again behind the editor. */
async function readAgain(shown: RegExp) {
  vi.spyOn(Date, 'now').mockReturnValue(Date.now() + 60_000)
  focusManager.setFocused(false)
  focusManager.setFocused(true)
  expect((await screen.findAllByText(shown)).length).toBeGreaterThan(0)
}

/** The bodies of the PATCHes sent from now on. */
function recordPatches(): unknown[] {
  const sent: unknown[] = []
  server.events.on('request:start', ({ request }) => {
    if (request.method === 'PATCH')
      void request
        .clone()
        .json()
        .then((b) => sent.push(b))
  })
  return sent
}

afterEach(() => {
  server.events.removeAllListeners()
  focusManager.setFocused(undefined)
})

describe('ItemEditor — an answer that comes when another item is open (wide)', () => {
  it.each([
    ['保存', 'PATCH'],
    ['删掉这一条', 'DELETE'],
  ])('a conflict from %s on one item does not reach the other', async (button, method) => {
    const { open, write, press } = await onWide()
    editedByOther(WALK, { title: '老街和码头' })
    await write(NOTE, '带伞')
    const { answered, release } = holdResponse(method)
    await press(button)
    expect(await answered).toBe(409)
    const other = await open(DINNER)
    await release()
    expect(other.editor.queryByRole('alert')).not.toBeInTheDocument()
    expect(screen.getByText(LATE)).toBeInTheDocument()
    expect(other.box(TITLE)).toHaveValue(DINNER)
    await other.write(NOTE, '靠窗')
    await other.press('保存')
    await waitFor(() => expect(dbItem(DINNER).note).toBe('靠窗'))
    expect(dbItem('老街和码头')).toMatchObject({ note: null, version: 2 })
  })

  it('a conflict on one item does not make 删掉这一条 delete it from the other', async () => {
    const { open, write, press } = await onWide()
    editedByOther(WALK, { title: '老街和码头' })
    await write(NOTE, '带伞')
    const { answered, release } = holdResponse('PATCH')
    await press('保存')
    expect(await answered).toBe(409)
    const other = await open(DINNER)
    await release()
    await other.press('删掉这一条')
    await waitFor(() => expect(db.items.some((i) => i.title === DINNER)).toBe(false))
    expect(db.items.some((i) => i.title === '老街和码头')).toBe(true)
  })

  it.each([
    ['保存', 'PATCH', 200],
    ['删掉这一条', 'DELETE', 204],
  ])('a success of %s does not close the other, which can be saved meanwhile', async (button, method, status) => {
    const { open, write, press } = await onWide()
    await write(NOTE, '带伞')
    const { answered, release } = holdResponse(method)
    await press(button)
    expect(await answered).toBe(status)
    const other = await open(DINNER)
    expect(other.editor.getByRole('button', { name: '保存' })).toBeEnabled()
    await other.write(NOTE, '靠窗')
    await release()
    expect(other.box(NOTE)).toHaveValue('靠窗')
    await other.press('保存')
    await waitFor(() => expect(dbItem(DINNER).note).toBe('靠窗'))
  })

  it('a new item that arrives late does not take the place of the open one', async () => {
    const { user, open } = await onWide()
    await user.click(screen.getByRole('button', { name: '加一项' }))
    const adding = hands(user, within(await screen.findByRole('complementary', { name: '加一项' })))
    await adding.write(TITLE, '便利店买水')
    const { answered, release } = holdResponse('POST')
    await adding.press('加上')
    expect(await answered).toBe(201)
    const other = await open(DINNER)
    await other.write(NOTE, '靠窗')
    await release()
    expect(await screen.findByText('已加上')).toBeInTheDocument()
    expect(other.box(NOTE)).toHaveValue('靠窗')
  })
})

describe('ItemEditor — an answer that comes after I left (phone)', () => {
  it('says so when the conflict comes after the sheet was closed, and shows what is stored', async () => {
    const { theySave, open, write, press } = await onPhone()
    theySave({ note: '走东口' })
    await write(TITLE, '老街夜游')
    const { answered, release } = holdResponse('PATCH')
    await press('保存')
    expect(await answered).toBe(409)
    await press('关闭面板')
    await release()
    expect(screen.getByText(LATE)).toBeInTheDocument()
    expect((await open()).box(NOTE)).toHaveValue('走东口')
  })

  it.each([
    ['the day', routes.day(SAMPLE.bookId, tripDay(0))],
    ['another page', routes.bookings(SAMPLE.bookId)],
  ])('says so when I went to %s without closing the sheet', async (_where, path) => {
    const { router, theySave, write, press } = await onPhone()
    theySave({ note: '走东口' })
    await write(TITLE, '老街夜游')
    const { answered, release } = holdResponse('PATCH')
    await press('保存')
    expect(await answered).toBe(409)
    await act(() => router.navigate(path))
    await closed()
    await release()
    expect(screen.getByText(LATE)).toBeInTheDocument()
  })

  it('a success is still said, and 撤回 there says how it went', async () => {
    const { user, router, stored, write, press } = await onPhone()
    await write(TITLE, '老街夜游')
    const { answered, release } = holdResponse('PATCH')
    await press('保存')
    expect(await answered).toBe(200)
    await act(() => router.navigate(routes.bookings(SAMPLE.bookId)))
    await closed()
    await release()
    expect(screen.getByText('已保存')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(stored().title).toBe(WALK))
    expect(await screen.findByText('已撤回')).toBeInTheDocument()
  })
})

describe('ItemEditor — their version is read again behind the editor', () => {
  it('asks, and keeps their note when I only changed the title', async () => {
    const { stored, theySave, write, press } = await onPhone()
    await write(TITLE, '老街夜游')
    theySave({ note: '走东口' })
    await readAgain(/走东口/)
    await press('保存')
    await press('还是用我的')
    await closed()
    expect(stored()).toMatchObject({ title: '老街夜游', note: '走东口' })
  })

  it('asks before mine replaces theirs in the same field', async () => {
    const { stored, theySave, editor, write, press } = await onPhone()
    await write(NOTE, '带伞')
    theySave({ note: '走东口' })
    await readAgain(/走东口/)
    await press('保存')
    expect(await editor.findByRole('alert')).toHaveTextContent('小禾刚改过这条')
    expect(stored().note).toBe('走东口')
  })

  it('does not ask after I moved the item myself with the editor open', async () => {
    const { stored, write, press, editor } = await onPhone()
    await write(TITLE, '老街夜游')
    await press('上移')
    await waitFor(() => expect(stored().version).toBe(2))
    await waitFor(() => expect(editor.getByRole('button', { name: '保存' })).toBeEnabled())
    await press('保存')
    await closed()
    expect(stored()).toMatchObject({ title: '老街夜游', version: 3 })
  })
})

describe('ItemEditor — 还是用我的 keeps what I did not touch', () => {
  it('keeps their address when I only changed the name of the place', async () => {
    const { stored, theySave, write, press } = await onPhone()
    theySave({ place: place('雾川老街', '雾川市老街 3') })
    await write(PLACE, '老街入口')
    await press('保存')
    await press('还是用我的')
    await closed()
    expect(stored().place).toEqual(place('老街入口', '雾川市老街 3'))
  })

  it('keeps the name they gave the place when I only added an address', async () => {
    const { stored, theySave, write, press } = await onPhone()
    theySave({ place: place('老街东口') })
    await write(ADDRESS, '雾川市老街 3')
    await press('保存')
    await press('还是用我的')
    await closed()
    expect(stored().place).toEqual(place('老街东口', '雾川市老街 3'))
  })

  it('keeps both of their changes through a second conflict', async () => {
    const { stored, theySave, editor, write, press } = await onPhone()
    theySave({ place: place('雾川老街', '雾川市老街 3') })
    await write(PLACE, '老街入口')
    await press('保存')
    await editor.findByRole('alert')
    theySave({ title: '老街和码头', note: '走东口' })
    await press('还是用我的')
    await waitFor(() => expect(editor.getByRole('alert')).toHaveTextContent('老街和码头'))
    await press('还是用我的')
    await closed()
    expect(stored()).toMatchObject({
      title: '老街和码头',
      note: '走东口',
      place: place('老街入口', '雾川市老街 3'),
    })
  })

  it('sends what I typed after the conflict appeared', async () => {
    const { stored, theySave, editor, write, press } = await onPhone()
    theySave({ note: '走东口' })
    await write(TITLE, '老街夜游')
    await press('保存')
    await editor.findByRole('alert')
    await write(TITLE, '老街夜游和拍照')
    await write(ADDRESS, '雾川市老街 3')
    await press('还是用我的')
    await closed()
    expect(stored()).toMatchObject({
      title: '老街夜游和拍照',
      note: '走东口',
      place: { address: '雾川市老街 3' },
    })
  })

  it('on the same field, mine wins with 还是用我的 and theirs with 用对方的', async () => {
    const { stored, theySave, box, write, press } = await onPhone()
    theySave({ note: '走东口' })
    await write(NOTE, '带伞')
    await press('保存')
    await press('用对方的')
    expect(box(NOTE)).toHaveValue('走东口')
    theySave({ note: '走西口' })
    await write(NOTE, '带伞')
    await press('保存')
    await press('还是用我的')
    await closed()
    expect(stored().note).toBe('带伞')
  })
})

describe('ItemEditor — sends only what changed', () => {
  it('clearing a field is a change; the others are not sent', async () => {
    const sent = recordPatches()
    const { write, press } = await onPhone(DINNER)
    await write(NOTE, '')
    await press('保存')
    await closed()
    expect(sent).toEqual([{ note: null }])
  })

  it('sends nothing when nothing changed', async () => {
    const sent = recordPatches()
    const { press } = await onPhone(DINNER)
    await press('保存')
    await closed()
    expect(screen.getByText('没有改动')).toBeInTheDocument()
    expect(sent).toEqual([])
  })

  it('sends nothing after a conflict when I took my changes back, and shows what is stored now', async () => {
    const sent = recordPatches()
    const { theySave, open, editor, write, press } = await onPhone()
    theySave({ note: '走东口' })
    await write(TITLE, '老街夜游')
    await press('保存')
    await editor.findByRole('alert')
    await write(TITLE, WALK)
    sent.length = 0
    await press('还是用我的')
    await closed()
    expect(sent).toEqual([])
    expect((await open()).box(NOTE)).toHaveValue('走东口')
  })

  it('does not put an older version over one that was read since', async () => {
    const { theySave, open, editor, write, press } = await onPhone()
    theySave({ note: '走东口' })
    await write(TITLE, '老街夜游')
    await press('保存')
    await editor.findByRole('alert')
    theySave({ note: '走西口' })
    await readAgain(/走西口/)
    await write(TITLE, WALK)
    await press('还是用我的')
    await closed()
    expect((await open()).box(NOTE)).toHaveValue('走西口')
  })
})

describe('ItemEditor — opened again in the moment it was saved', () => {
  it('starts from what was saved, and saving that asks nothing', async () => {
    const { user, stored, write, press } = await onPhone()
    const edit = screen.getByRole('button', { name: '编辑', hidden: true })
    await write(TITLE, '老街夜游')
    const pressed = whenShown('老街夜游', 'h1', () => edit.click())
    await press('保存')
    await pressed
    await settled()
    const again = hands(user, within(await screen.findByRole('dialog', { name: '改这一条' })))
    expect(again.box(TITLE)).toHaveValue('老街夜游')
    await again.write(NOTE, '带伞')
    await again.press('保存')
    await closed()
    expect(stored()).toMatchObject({ title: '老街夜游', note: '带伞', version: 3 })
  })
})

describe('ItemEditor — the same item opened again before the answer came', () => {
  it.each(['before', 'after'])(
    'keeps both of my changes when the first answer comes %s the second save',
    async (when) => {
      const { stored, open, write, press } = await onPhone()
      await write(TITLE, '老街夜游')
      const { answered, release } = holdResponse('PATCH')
      await press('保存')
      expect(await answered).toBe(200)
      await press('关闭面板')
      const again = await open()
      await again.write(NOTE, '带伞')
      if (when === 'before') await release()
      expect(again.box(NOTE)).toHaveValue('带伞')
      await again.press('保存')
      expect(await again.editor.findByRole('alert')).toHaveTextContent('你刚改过这条')
      await again.press('还是用我的')
      await closed()
      if (when === 'after') await release()
      expect(stored()).toMatchObject({ title: '老街夜游', note: '带伞' })
      expect((await open()).box(NOTE)).toHaveValue('带伞')
    },
  )
})

describe('ItemEditor — a new item', () => {
  it('has closed by the time the item is in the list, so the next one stays open', async () => {
    const { user } = renderApp(routes.day(SAMPLE.bookId, tripDay(0)))
    await user.click(await screen.findByRole('button', { name: '加一项' }))
    let sheet = hands(user, within(await screen.findByRole('dialog', { name: '加一项' })))
    await sheet.write(TITLE, '便利店买水')
    // The day is read again at once, the bookings only later.
    let letGo = () => {}
    const later = new Promise<undefined>((resolve) => (letGo = () => resolve(undefined)))
    server.use(http.get(api('/books/:bookId/bookings'), () => later))
    await sheet.press('加上')
    await waitFor(() => expect(timelineTitles().at(-1)).toContain('便利店买水'))
    await user.click(screen.getByRole('button', { name: '加一项' }))
    sheet = hands(user, within(await screen.findByRole('dialog', { name: '加一项' })))
    await sheet.write(TITLE, '散步回去')
    letGo()
    await act(() => new Promise((resolve) => setTimeout(resolve, 100)))
    expect(sheet.box(TITLE)).toBeInTheDocument()
    expect(sheet.box(TITLE)).toHaveValue('散步回去')
  })
  it.each([
    [390, 'dialog'],
    [1280, 'complementary'],
  ])('加一项 pressed in the moment the last one shows in the list opens an empty form (%i)', async (width, role) => {
    setViewport(width)
    const { user } = renderApp(routes.day(SAMPLE.bookId, tripDay(0)))
    const add = await screen.findByRole('button', { name: '加一项' })
    const opened = async () => hands(user, within(await screen.findByRole(role, { name: '加一项' })))
    await user.click(add)
    const first = await opened()
    await first.write(TITLE, '放行李')
    await user.click(first.editor.getByRole('radio', { name: '具体时刻' }))
    fireEvent.change(first.editor.getByLabelText('时刻'), { target: { value: '16:00' } })
    const pressed = whenShown('放行李', 'ol button, ul button', () => add.click())
    await first.press('加上')
    await pressed
    await settled()
    const next = await opened()
    expect(next.box(TITLE)).toHaveValue('')
    await user.type(next.box(TITLE), '散步回去')
    await next.press('加上')
    await waitFor(() => expect(dbItem('散步回去').time).toEqual({ kind: 'none' }))
    expect(dbItem('放行李').time).toEqual({ kind: 'exact', start: '16:00' })
  })

  it('加一项 pressed again while I type keeps what I typed (wide)', async () => {
    setViewport(1280)
    const { user } = renderApp(routes.day(SAMPLE.bookId, tripDay(0)))
    await user.click(await screen.findByRole('button', { name: '加一项' }))
    const adding = hands(user, within(await screen.findByRole('complementary', { name: '加一项' })))
    await adding.write(TITLE, '便利店买水')
    await user.click(screen.getByRole('button', { name: '加一项' }))
    await settled()
    expect(adding.box(TITLE)).toHaveValue('便利店买水')
  })

  it('opens beside the day on a wide screen', async () => {
    setViewport(1280)
    const { user } = renderApp(routes.day(SAMPLE.bookId, tripDay(0)))
    await user.click(await screen.findByRole('button', { name: '加一项' }))
    const adding = hands(user, within(await screen.findByRole('complementary', { name: '加一项' })))
    await adding.write(TITLE, '便利店买水')
    await adding.press('加上')
    expect(await screen.findByRole('article', { name: '便利店买水 的详情' })).toBeInTheDocument()
  })
})
