import { focusManager } from '@tanstack/react-query'
import { act, screen, waitFor, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { AiConnection, AiConnectionPatch } from '@/api/ai.types'
import { request } from '@/api/client'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import { SAMPLE_HISTORY } from '@/mocks/fixtures/sampleHistory'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { apiError } from '@/mocks/http'
import { uuid } from '@/mocks/ids'
import { server } from '@/mocks/server'
import { holdResponse } from '@/test/holdResponse'
import { renderApp } from '@/test/render'

const WINTER = uuid(0x2)
const NEW = uuid(0x3)
const LATE = '刚才的改动没有保存，有人先改过。'
const READ_ONLY: AiConnectionPatch = { access: 'read', can_create_books: false }

function stored(): AiConnection {
  const conn = db.aiConnections.find((c) => c.id === SAMPLE_HISTORY.connections.mine)
  if (!conn) throw new Error('fixture')
  return conn
}

/** The same person saves the connection on another device first. */
const otherDevice = (patch: AiConnectionPatch) =>
  request(`/me/ai-connections/${stored().id}`, { method: 'PATCH', ifMatch: stored().version, body: patch })

const card = (client = 'Claude') =>
  within(screen.getByRole('heading', { level: 3, name: client, hidden: true }).closest('li') as HTMLElement)

async function openScope() {
  const app = renderApp(routes.connectAi())
  await screen.findByRole('heading', { level: 3, name: 'Claude' })
  const open = async (client = 'Claude') => {
    await app.user.click(card(client).getByRole('button', { name: '改范围' }))
    const sheet = within(await screen.findByRole('dialog', { name: `${client} 能碰什么` }))
    await sheet.findByRole('checkbox', { name: '示例之旅（冬）' })
    return sheet
  }
  const sheet = await open()
  const toggle = (name: string) => app.user.click(sheet.getByRole('checkbox', { name }))
  const pick = (name: string) => app.user.click(sheet.getByRole('radio', { name }))
  const press = async (name: string) => app.user.click(await screen.findByRole('button', { name }))
  return { ...app, sheet, open, toggle, pick, press }
}

const closed = () => waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

/** Back in the tab after a minute: the list is read again behind the sheet. */
function readAgain() {
  vi.spyOn(Date, 'now').mockReturnValue(Date.now() + 60_000)
  focusManager.setFocused(false)
  focusManager.setFocused(true)
}

/** The bodies of the PATCHes sent from now on. */
function recordPatches(): unknown[] {
  const sent: unknown[] = []
  server.events.on('request:start', ({ request: r }) => {
    if (r.method === 'PATCH')
      void r
        .clone()
        .json()
        .then((b) => sent.push(b))
  })
  return sent
}

function addBook(id: string, title: string) {
  const book = db.books[0]
  if (!book) throw new Error('fixture')
  db.books.push({ ...book, id, book_id: id, title })
}

beforeEach(() => addBook(WINTER, '示例之旅（冬）'))

afterEach(() => {
  server.events.removeAllListeners()
  focusManager.setFocused(undefined)
})

describe('ScopeSheet — 还是用我的 never gives back what I did not touch', () => {
  it('stays read-only when another device took the write access away and I only changed the books', async () => {
    const { toggle, press } = await openScope()
    await otherDevice(READ_ONLY)
    await toggle('示例之旅（冬）')
    await press('保存')
    await press('还是用我的')
    await screen.findByText('范围已保存')
    expect(stored()).toMatchObject({ ...READ_ONLY, book_ids: [SAMPLE.bookId, WINTER] })
  })

  it('still asks, and stays read-only, when the page read the change again behind the open sheet', async () => {
    const { toggle, press } = await openScope()
    await otherDevice(READ_ONLY)
    readAgain()
    await waitFor(() => expect(card().getByText('只读')).toBeInTheDocument())
    await toggle('示例之旅（冬）')
    await press('保存')
    expect(await screen.findByRole('alert')).toHaveTextContent('只读 · 能碰：示例之旅')
    await press('还是用我的')
    await screen.findByText('范围已保存')
    expect(stored()).toMatchObject({ ...READ_ONLY, book_ids: [SAMPLE.bookId, WINTER] })
  })

  it('stays read-only through a second conflict', async () => {
    const { toggle, press } = await openScope()
    await otherDevice({ hold_changes: true })
    await toggle('示例之旅（冬）')
    await press('保存')
    await screen.findByRole('alert')
    await otherDevice(READ_ONLY)
    await press('还是用我的')
    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('只读'))
    await press('还是用我的')
    await screen.findByText('范围已保存')
    expect(stored()).toMatchObject({ ...READ_ONLY, hold_changes: true, book_ids: [SAMPLE.bookId, WINTER] })
  })

  it('sends what I changed after the conflict appeared', async () => {
    const { toggle, press, sheet } = await openScope()
    await otherDevice(READ_ONLY)
    await toggle('示例之旅（冬）')
    await press('保存')
    await sheet.findByRole('alert')
    await toggle('示例之旅')
    await press('还是用我的')
    await closed()
    expect(stored()).toMatchObject({ ...READ_ONLY, book_ids: [WINTER] })
  })

  it('on the same field, theirs wins with 用对方的 and mine with 还是用我的', async () => {
    const { toggle, pick, press, sheet } = await openScope()
    await otherDevice({ book_ids: [WINTER] })
    await toggle('示例之旅')
    await press('保存')
    await press('用对方的')
    expect(sheet.getByRole('checkbox', { name: '示例之旅' })).not.toBeChecked()
    expect(sheet.getByRole('checkbox', { name: '示例之旅（冬）' })).toBeChecked()
    expect(stored().book_ids).toEqual([WINTER])

    await otherDevice(READ_ONLY)
    await pick('只读')
    await pick('可以改')
    await toggle('示例之旅（冬）')
    await press('保存')
    await press('用对方的')
    expect(sheet.getByRole('radio', { name: '只读' })).toBeChecked()
    await otherDevice({ book_ids: [SAMPLE.bookId] })
    await pick('可以改')
    await toggle('示例之旅（冬）')
    await press('保存')
    await press('还是用我的')
    await closed()
    expect(stored()).toMatchObject({ access: 'write', book_ids: [] })
  })

  it('making it read-only also turns off opening books that another device turned on', async () => {
    await otherDevice({ can_create_books: false })
    const { pick, press } = await openScope()
    await otherDevice({ can_create_books: true })
    await pick('只读')
    await press('保存')
    await press('还是用我的')
    await closed()
    expect(stored()).toMatchObject(READ_ONLY)
  })

  it('asks for 可以改 when I only turned on opening books and it is read-only now', async () => {
    await otherDevice({ can_create_books: false })
    const { toggle, pick, press, sheet } = await openScope()
    await otherDevice({ access: 'read' })
    const sent = recordPatches()
    await toggle('能替我开新书')
    await press('保存')
    await sheet.findByRole('alert')
    sent.length = 0
    await press('还是用我的')
    expect(sheet.getByRole('radio', { name: '只读' })).toBeChecked()
    expect(sheet.getByText('开新书要先选"可以改"。')).toBeInTheDocument()
    expect(sheet.queryByRole('alert')).not.toBeInTheDocument()
    expect(sent).toEqual([])
    expect(stored()).toMatchObject(READ_ONLY)

    await pick('可以改')
    await press('保存')
    await closed()
    expect(stored()).toMatchObject({ access: 'write', can_create_books: true })
  })
})

describe('ScopeSheet — after a conflict the form shows what 还是用我的 will save', () => {
  type Sheet = Awaited<ReturnType<typeof openScope>>['sheet']

  /** What the form shows, as the server would store it. */
  const shown = (sheet: Sheet) => {
    const ticked = (name: string) => sheet.getByRole<HTMLInputElement>('checkbox', { name }).checked
    return {
      book_ids: [...(ticked('示例之旅') ? [SAMPLE.bookId] : []), ...(ticked('示例之旅（冬）') ? [WINTER] : [])],
      access: sheet.getByRole<HTMLInputElement>('radio', { name: '只读' }).checked ? 'read' : 'write',
      can_create_books: ticked('能替我开新书'),
    }
  }

  /** The form shows `scope`; 还是用我的 then stores just that. */
  async function saves(app: Awaited<ReturnType<typeof openScope>>, scope: ReturnType<typeof shown>) {
    expect(shown(app.sheet)).toEqual(scope)
    await app.press('还是用我的')
    await closed()
    expect(stored()).toMatchObject(scope)
  }

  /** Open on `before`; add a book while another device saves `theirs`; save, and get the conflict. */
  async function conflictOn(before: AiConnectionPatch, theirs: AiConnectionPatch) {
    await otherDevice(before)
    const app = await openScope()
    await otherDevice(theirs)
    await app.toggle('示例之旅（冬）')
    await app.press('保存')
    await app.sheet.findByRole('alert')
    return app
  }

  const BOTH = [SAMPLE.bookId, WINTER]
  const NO_CREATE = { access: 'write', can_create_books: false } as const

  it('shows 可以改 when another device gave the write access', async () => {
    const app = await conflictOn(READ_ONLY, { access: 'write' })
    await saves(app, { book_ids: BOTH, ...NO_CREATE })
  })

  it('shows 能替我开新书 on when another device turned it on', async () => {
    const app = await conflictOn(NO_CREATE, { can_create_books: true })
    await saves(app, { book_ids: BOTH, access: 'write', can_create_books: true })
  })

  it('sends 只读 when I pick it after the conflict, though it was 只读 when I opened', async () => {
    const app = await conflictOn(READ_ONLY, { access: 'write', can_create_books: true })
    await app.pick('只读')
    await saves(app, { book_ids: BOTH, access: 'read', can_create_books: false })
  })

  it('sends 能替我开新书 off when I turn it off after the conflict, though it was off when I opened', async () => {
    const app = await conflictOn(NO_CREATE, { can_create_books: true })
    await app.toggle('能替我开新书')
    await saves(app, { book_ids: BOTH, ...NO_CREATE })
  })

  it('follows them again at a second conflict', async () => {
    const app = await conflictOn(READ_ONLY, { access: 'write', can_create_books: true })
    expect(shown(app.sheet)).toEqual({ book_ids: BOTH, access: 'write', can_create_books: true })
    await otherDevice(READ_ONLY)
    await app.press('还是用我的')
    await waitFor(() => expect(app.sheet.getByRole('alert')).toHaveTextContent('只读'))
    await saves(app, { book_ids: BOTH, access: 'read', can_create_books: false })
  })

  it('keeps the 只读 I picked at a second conflict, also when theirs was the same in between', async () => {
    const app = await openScope()
    await otherDevice(READ_ONLY)
    await app.pick('只读')
    await app.toggle('示例之旅（冬）')
    await app.press('保存')
    await app.sheet.findByRole('alert')
    await otherDevice({ access: 'write' })
    await app.press('还是用我的')
    await waitFor(() => expect(app.sheet.getByRole('alert')).toHaveTextContent('可以改'))
    await saves(app, { book_ids: BOTH, access: 'read', can_create_books: false })
  })

  it('saves the books I had when I opened, when I go back to them after both of us changed them', async () => {
    const app = await conflictOn({ hold_changes: true }, { book_ids: [WINTER] })
    await app.toggle('示例之旅（冬）')
    await saves(app, { book_ids: [SAMPLE.bookId], access: 'write', can_create_books: true })
  })

  it('takes no changes while the answer is on its way, and again once it is in', async () => {
    const app = await openScope()
    await otherDevice(READ_ONLY)
    await app.toggle('示例之旅（冬）')
    const { answered, release } = holdResponse('PATCH')
    await app.press('保存')
    expect(await answered).toBe(409)
    await app.toggle('示例之旅')
    await release()
    expect(shown(app.sheet)).toEqual({ book_ids: BOTH, access: 'read', can_create_books: false })
    await app.toggle('示例之旅')
    await saves(app, { book_ids: [WINTER], access: 'read', can_create_books: false })
  })

  it('保存 is not a choice: it asks again and stores nothing', async () => {
    const app = await conflictOn(READ_ONLY, { access: 'write' })
    const { version } = stored()
    await app.press('保存')
    await waitFor(() => expect(app.sheet.getByRole('button', { name: '保存' })).toBeEnabled())
    expect(app.sheet.getByRole('alert')).toBeInTheDocument()
    expect(stored()).toMatchObject({ version, book_ids: [SAMPLE.bookId] })
  })
})

describe('ScopeSheet — while it is being saved', () => {
  type App = Awaited<ReturnType<typeof openScope>>

  /** Press `button`; before the answer is in, pick 只读. What is stored is what the form showed at the end. */
  async function pickMeanwhile(app: App, button: string) {
    const { answered, release } = holdResponse('PATCH')
    await app.press(button)
    expect(await answered).toBe(200)
    await app.pick('只读')
    const access = app.sheet.getByRole<HTMLInputElement>('radio', { name: '只读' }).checked ? 'read' : 'write'
    await release()
    await closed()
    expect(screen.getByText('范围已保存')).toBeInTheDocument()
    expect(stored().access).toBe(access)
  }

  it('says 范围已保存 only of what the form shows', async () => {
    await otherDevice(READ_ONLY)
    const app = await openScope()
    await app.pick('可以改')
    await pickMeanwhile(app, '保存')
  })

  it('also after 还是用我的', async () => {
    await otherDevice(READ_ONLY)
    const app = await openScope()
    await otherDevice({ hold_changes: true })
    await app.pick('可以改')
    await app.press('保存')
    await app.sheet.findByRole('alert')
    await pickMeanwhile(app, '还是用我的')
  })

  it('can be changed again after it failed', async () => {
    server.use(http.patch('*/api/v1/me/ai-connections/:id', () => apiError('internal'), { once: true }))
    const { pick, press, sheet } = await openScope()
    await pick('只读')
    await press('保存')
    await waitFor(() => expect(sheet.getByRole('button', { name: '保存' })).toBeEnabled())
    expect(sheet.getByRole('radio', { name: '只读' })).toBeChecked()
    await pick('可以改')
    expect(sheet.getByRole('radio', { name: '可以改' })).toBeChecked()
  })
})

describe('ScopeSheet — a book in the scope that this page has not read yet', () => {
  const NEW_BOOK = '示例之旅（新）'
  const UNREAD = '没有保存：书的列表没能加载出来，再试一次。'
  const LOOK_AGAIN = '还没有保存：书的列表刚更新，看一下再保存。'

  /** Another device (or the AI itself) opens a book, and it joins the scope. */
  const newBookJoins = async (patch: AiConnectionPatch = {}) => {
    addBook(NEW, NEW_BOOK)
    await otherDevice({ ...patch, book_ids: [...stored().book_ids, NEW] })
  }
  const booksFail = () => server.use(http.get('*/api/v1/books', () => apiError('internal')))

  /** GET /books waits until the returned function is called. */
  function holdBooks() {
    let letGo = () => {}
    const released = new Promise<void>((resolve) => (letGo = resolve))
    server.use(
      http.get('*/api/v1/books', async () => {
        await released
      }),
    )
    return () => letGo()
  }

  /** Read-only when I opened; the new book joined; I only picked 可以改, and pressed 保存. */
  async function saveWrite(prepare: () => void = () => {}) {
    await otherDevice(READ_ONLY)
    const app = await openScope()
    await newBookJoins()
    prepare()
    await app.pick('可以改')
    await app.press('保存')
    return app
  }

  /** The list of connections has the new book, the list of books does not: a conflict on the switch read only the first. */
  async function openWithUnreadBook() {
    const app = await openScope()
    await app.press('关闭面板')
    await newBookJoins(READ_ONLY)
    await app.user.click(card().getByRole('switch'))
    await app.press('用对方的')
    await waitFor(() => expect(card().getByText('只读')).toBeInTheDocument())
    const sheet = await app.open()
    expect(sheet.queryByRole('checkbox', { name: NEW_BOOK })).not.toBeInTheDocument()
    await app.user.click(sheet.getByRole('radio', { name: '可以改' }))
    return { ...app, sheet }
  }

  it('after a conflict the form shows it, ticked, before 还是用我的 makes it writable', async () => {
    const { sheet, press } = await saveWrite()
    expect(await sheet.findByRole('alert')).toHaveTextContent('只读 · 能碰：示例之旅、示例之旅（新）')
    expect(sheet.getByRole('checkbox', { name: NEW_BOOK })).toBeChecked()
    await press('还是用我的')
    await closed()
    expect(stored()).toMatchObject({ access: 'write', book_ids: [SAMPLE.bookId, NEW] })
  })

  it('after a conflict the form shows it, not ticked, when I changed the books too', async () => {
    const { sheet, toggle, press } = await openScope()
    await newBookJoins()
    await toggle('示例之旅（冬）')
    await press('保存')
    await sheet.findByRole('alert')
    expect(sheet.getByRole('checkbox', { name: NEW_BOOK })).not.toBeChecked()
    await press('还是用我的')
    await closed()
    expect(stored().book_ids).toEqual([SAMPLE.bookId, WINTER])
  })

  it('does not offer 还是用我的 before the books are read', async () => {
    let release = () => {}
    const { sheet } = await saveWrite(() => (release = holdBooks()))
    await waitFor(() => expect(card().getByText(/一本没能显示书名的书/)).toBeInTheDocument())
    expect(sheet.queryByRole('button', { name: '还是用我的' })).not.toBeInTheDocument()
    expect(sheet.getByRole('button', { name: '正在保存' })).toBeDisabled()
    expect(sheet.getByRole('radio', { name: '只读' })).toBeDisabled()
    release()
    expect(await sheet.findByRole('button', { name: '还是用我的' })).toBeEnabled()
    expect(sheet.getByRole('checkbox', { name: NEW_BOOK })).toBeChecked()
  })

  it('says it was not saved when the books could not be read after a conflict, and asks at the next try', async () => {
    const { sheet, press } = await saveWrite(booksFail)
    expect(await screen.findByText(UNREAD)).toBeInTheDocument()
    expect(sheet.queryByRole('button', { name: '还是用我的' })).not.toBeInTheDocument()
    await press('保存')
    await waitFor(() => expect(sheet.getByRole('button', { name: '保存' })).toBeEnabled())
    expect(stored()).toMatchObject(READ_ONLY)

    server.resetHandlers()
    await press('保存')
    await sheet.findByRole('alert')
    expect(sheet.getByRole('checkbox', { name: NEW_BOOK })).toBeChecked()
    expect(stored()).toMatchObject(READ_ONLY)
  })

  it('says it was not saved when I closed the sheet while the books were being read', async () => {
    let release = () => {}
    const { press } = await saveWrite(() => (release = holdBooks()))
    await waitFor(() => expect(card().getByText(/一本没能显示书名的书/)).toBeInTheDocument())
    await press('关闭面板')
    release()
    expect(await screen.findByText(LATE)).toBeInTheDocument()
    expect(stored()).toMatchObject(READ_ONLY)
  })

  it('without a conflict, shows it first and saves only at the next 保存', async () => {
    const { sheet, press } = await openWithUnreadBook()
    await press('保存')
    expect(await screen.findByText(LOOK_AGAIN)).toBeInTheDocument()
    expect(sheet.getByRole('checkbox', { name: NEW_BOOK })).toBeChecked()
    expect(stored()).toMatchObject(READ_ONLY)
    await press('保存')
    await closed()
    expect(stored()).toMatchObject({ access: 'write', book_ids: [SAMPLE.bookId, NEW] })
  })

  it('without a conflict, saves nothing when the books could not be read', async () => {
    const { press } = await openWithUnreadBook()
    booksFail()
    await press('保存')
    expect(await screen.findByText(UNREAD)).toBeInTheDocument()
    expect(stored()).toMatchObject(READ_ONLY)
  })

  it('a book I am no longer in does not stop me from saving', async () => {
    Object.assign(stored(), { book_ids: [SAMPLE.bookId, NEW] })
    const { pick, press } = await openScope()
    await pick('只读')
    await press('保存')
    await closed()
    expect(stored()).toMatchObject({ ...READ_ONLY, book_ids: [SAMPLE.bookId, NEW] })
  })
})

describe('ScopeSheet — taking access back does not wait for the list of books', () => {
  const UNREAD = '没有保存：书的列表没能加载出来，再试一次。'
  const booksFail = () => server.use(http.get('*/api/v1/books', () => apiError('internal')))
  const booksHang = () => server.use(http.get('*/api/v1/books', () => new Promise<never>(() => {})))

  /** 改范围 on a page that has no list of books. */
  async function openWithoutBooks() {
    const { user } = renderApp(routes.connectAi())
    await screen.findByRole('heading', { level: 3, name: 'Claude' })
    await user.click(card().getByRole('button', { name: '改范围' }))
    const sheet = within(await screen.findByRole('dialog', { name: 'Claude 能碰什么' }))
    expect(sheet.queryByRole('checkbox', { name: '示例之旅' })).not.toBeInTheDocument()
    return { user, sheet }
  }

  it.each([
    ['failed', booksFail],
    ['is still loading', booksHang],
  ])('saves 只读 when the list %s', async (_how, noBooks) => {
    noBooks()
    const sent = recordPatches()
    const { user, sheet } = await openWithoutBooks()
    await user.click(sheet.getByRole('radio', { name: '只读' }))
    await user.click(sheet.getByRole('button', { name: '保存' }))
    await closed()
    expect(sent).toEqual([READ_ONLY])
    expect(stored()).toMatchObject({ ...READ_ONLY, book_ids: [SAMPLE.bookId] })
  })

  it('saves 能替我开新书 off, but not on', async () => {
    booksFail()
    const { user, sheet } = await openWithoutBooks()
    await user.click(sheet.getByRole('checkbox', { name: '能替我开新书' }))
    await user.click(sheet.getByRole('button', { name: '保存' }))
    await closed()
    expect(stored()).toMatchObject({ access: 'write', can_create_books: false })

    await user.click(card().getByRole('button', { name: '改范围' }))
    const again = within(await screen.findByRole('dialog'))
    await user.click(again.getByRole('checkbox', { name: '能替我开新书' }))
    await user.click(again.getByRole('button', { name: '保存' }))
    expect(await screen.findByText(UNREAD)).toBeInTheDocument()
    expect(stored()).toMatchObject({ access: 'write', can_create_books: false })
  })

  it('does not save 可以改', async () => {
    await otherDevice(READ_ONLY)
    booksFail()
    const { user, sheet } = await openWithoutBooks()
    await user.click(sheet.getByRole('radio', { name: '可以改' }))
    await user.click(sheet.getByRole('button', { name: '保存' }))
    expect(await screen.findByText(UNREAD)).toBeInTheDocument()
    expect(stored()).toMatchObject(READ_ONLY)
  })

  /** A new book joined on another device, which also saved `theirs`; from now on the list cannot be read. */
  async function theyAddBook(theirs: AiConnectionPatch, noBooks = booksFail) {
    const app = await openScope()
    addBook(NEW, '示例之旅（新）')
    await otherDevice({ ...theirs, book_ids: [SAMPLE.bookId, NEW] })
    noBooks()
    return app
  }

  it.each([
    ['cannot be read', booksFail],
    ['does not answer', booksHang],
  ])('after a conflict it still asks first, then saves 只读, when the list %s', async (_how, noBooks) => {
    const { pick, press, sheet } = await theyAddBook({}, noBooks)
    const { version } = stored()
    const sent = recordPatches()
    await pick('只读')
    await press('保存')
    expect(await sheet.findByRole('alert')).toHaveTextContent('可以改')
    expect(stored()).toMatchObject({ version, access: 'write' })
    await press('还是用我的')
    await closed()
    expect(sent).toEqual([READ_ONLY, READ_ONLY])
    expect(stored()).toMatchObject({ ...READ_ONLY, book_ids: [SAMPLE.bookId, NEW] })
  })

  describe('撤回 would give it back: only when I could see every book in the scope', () => {
    const undoOffered = async () => {
      expect(await screen.findByText('范围已保存')).toBeInTheDocument()
      return screen.queryByRole('button', { name: '撤回' }) !== null
    }

    it.each([
      ['failed', booksFail],
      ['is still loading', booksHang],
    ])('is not offered when the list %s', async (_how, noBooks) => {
      noBooks()
      const { user, sheet } = await openWithoutBooks()
      await user.click(sheet.getByRole('radio', { name: '只读' }))
      await user.click(sheet.getByRole('button', { name: '保存' }))
      expect(await undoOffered()).toBe(false)
    })

    it('is not offered when the list is an old one, without a book of the scope', async () => {
      const app = await openScope()
      await app.press('关闭面板')
      addBook(NEW, '示例之旅（新）')
      await otherDevice({ book_ids: [SAMPLE.bookId, NEW] })
      await app.user.click(card().getByRole('switch'))
      await app.press('用对方的')
      await waitFor(() => expect(card().getByText(/一本没能显示书名的书/)).toBeInTheDocument())
      const sheet = await app.open()
      await app.user.click(sheet.getByRole('radio', { name: '只读' }))
      await app.press('保存')
      expect(await undoOffered()).toBe(false)
      expect(stored()).toMatchObject({ ...READ_ONLY, book_ids: [SAMPLE.bookId, NEW] })
    })

    it.each([
      ['cannot be read', booksFail],
      ['does not answer', booksHang],
    ])('is not offered after a conflict when the list %s', async (_how, noBooks) => {
      const { pick, press, sheet } = await theyAddBook({}, noBooks)
      await pick('只读')
      await press('保存')
      expect(await sheet.findByRole('alert')).toHaveTextContent('能碰：示例之旅、一本没能显示书名的书')
      await press('还是用我的')
      expect(await undoOffered()).toBe(false)
    })

    it('is not offered on the word of a list asked for before the last conflict', async () => {
      const { pick, press, sheet } = await openScope()
      await otherDevice({ hold_changes: true })
      let answer = () => {}
      const old = { items: db.books.map((b) => ({ ...b })), next_cursor: null }
      const released = new Promise<void>((resolve) => (answer = resolve))
      server.use(http.get('*/api/v1/books', () => released.then(() => HttpResponse.json(old))))
      await pick('只读')
      await press('保存')
      await sheet.findByRole('alert')
      addBook(NEW, '示例之旅（新）')
      await otherDevice({ book_ids: [SAMPLE.bookId, NEW] })
      booksFail()
      await press('还是用我的')
      await waitFor(() => expect(sheet.getByRole('alert')).toHaveTextContent('一本没能显示书名的书'))
      answer()
      await act(() => new Promise((resolve) => setTimeout(resolve, 50)))
      await press('还是用我的')
      expect(await undoOffered()).toBe(false)
    })

    it('works when I could see them all, also after a conflict that added one', async () => {
      const { pick, press, sheet } = await theyAddBook({}, () => {})
      await pick('只读')
      await press('保存')
      await sheet.findByRole('alert')
      expect(await sheet.findByRole('checkbox', { name: '示例之旅（新）' })).toBeChecked()
      await press('还是用我的')
      await closed()
      expect(stored()).toMatchObject(READ_ONLY)
      await press('撤回')
      expect(await screen.findByText('已改回去')).toBeInTheDocument()
      expect(stored()).toMatchObject({ access: 'write', can_create_books: true, book_ids: [SAMPLE.bookId, NEW] })
    })

    it('works when I could see them all, without a conflict', async () => {
      const { pick, press } = await openScope()
      await pick('只读')
      await press('保存')
      await closed()
      await press('撤回')
      expect(await screen.findByText('已改回去')).toBeInTheDocument()
      expect(stored()).toMatchObject({ access: 'write', can_create_books: true })
    })

    it('is offered when the missing one is a book I am no longer in: not in the list read again either', async () => {
      const { pick, press, sheet } = await openScope()
      await otherDevice({ hold_changes: true })
      Object.assign(stored(), { book_ids: [SAMPLE.bookId, NEW] })
      const { answered, release } = holdResponse('GET')
      await pick('只读')
      await press('保存')
      await sheet.findByRole('alert')
      expect(await answered).toBe(200)
      await release()
      await press('还是用我的')
      expect(await undoOffered()).toBe(true)
    })
  })

  it('after that conflict, 可以改 still needs the list', async () => {
    const { pick, press, sheet } = await theyAddBook(READ_ONLY)
    await pick('只读')
    await press('保存')
    await sheet.findByRole('alert')
    await pick('可以改')
    await press('还是用我的')
    expect(await screen.findByText(UNREAD)).toBeInTheDocument()
    expect(stored()).toMatchObject(READ_ONLY)
  })

  it('after a conflict, 只读 together with other books still needs the list', async () => {
    const { pick, toggle, press, sheet } = await theyAddBook({})
    const { version } = stored()
    await toggle('示例之旅（冬）')
    await pick('只读')
    await press('保存')
    expect(await screen.findByText(UNREAD)).toBeInTheDocument()
    expect(sheet.queryByRole('button', { name: '还是用我的' })).not.toBeInTheDocument()
    expect(stored().version).toBe(version)
  })
})

describe('ScopeSheet — sends only what changed', () => {
  it('sends the books alone when only they changed', async () => {
    const sent = recordPatches()
    const { toggle, press } = await openScope()
    await toggle('示例之旅（冬）')
    await press('保存')
    await closed()
    expect(sent).toEqual([{ book_ids: [SAMPLE.bookId, WINTER] }])
  })

  it('sends nothing when nothing changed, also after ticking a book off and on', async () => {
    const sent = recordPatches()
    const { toggle, press } = await openScope()
    await toggle('示例之旅')
    await toggle('示例之旅')
    await press('保存')
    await closed()
    expect(screen.getByText('没有改动')).toBeInTheDocument()
    expect(sent).toEqual([])
  })

  it('after taking back all of my changes, 还是用我的 sends nothing and the sheet opens with what is stored', async () => {
    const sent = recordPatches()
    const { toggle, press, open, sheet } = await openScope()
    await otherDevice(READ_ONLY)
    await toggle('示例之旅（冬）')
    await press('保存')
    await sheet.findByRole('alert')
    await toggle('示例之旅（冬）')
    sent.length = 0
    await press('还是用我的')
    await closed()
    expect(sent).toEqual([])
    expect((await open()).getByRole('radio', { name: '只读' })).toBeChecked()
  })
})

describe('ScopeSheet — closed without choosing after a conflict', () => {
  it('shows what is stored now on the card and when opened again', async () => {
    const { toggle, press, open, sheet } = await openScope()
    await otherDevice(READ_ONLY)
    await toggle('示例之旅（冬）')
    await press('保存')
    await sheet.findByRole('alert')
    await press('关闭面板')
    expect(card().getByText('只读')).toBeInTheDocument()
    expect((await open()).getByRole('radio', { name: '只读' })).toBeChecked()
  })
})

describe('ScopeSheet — an answer that comes after it was closed', () => {
  /** Save a change of the books, and close the sheet before the answer (`status`) is in. */
  async function closeWhileSaving(status: number) {
    const app = await openScope()
    if (status === 409) await otherDevice(READ_ONLY)
    await app.toggle('示例之旅（冬）')
    const { answered, release } = holdResponse('PATCH')
    await app.press('保存')
    expect(await answered).toBe(status)
    await app.press('关闭面板')
    return { ...app, release }
  }

  it('a conflict does not show in the same connection opened again, which saves as usual', async () => {
    const { open, user, release } = await closeWhileSaving(409)
    const again = await open()
    expect(again.getByRole('button', { name: '保存' })).toBeEnabled()
    await release()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(screen.getByText(LATE)).toBeInTheDocument()
    expect(again.getByRole('checkbox', { name: '示例之旅（冬）' })).not.toBeChecked()
    await user.click(again.getByRole('checkbox', { name: '示例之旅' }))
    await user.click(again.getByRole('button', { name: '保存' }))
    await user.click(await again.findByRole('button', { name: '还是用我的' }))
    await closed()
    expect(stored()).toMatchObject({ ...READ_ONLY, book_ids: [] })
  })

  it('a conflict does not show on another connection', async () => {
    const { open, release } = await closeWhileSaving(409)
    await open('灯塔笔记')
    await release()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(screen.getByText(LATE)).toBeInTheDocument()
    expect(card().getByText('只读')).toBeInTheDocument()
  })

  it('a success does not close the sheet opened since', async () => {
    const { open, user, release } = await closeWhileSaving(200)
    const again = await open()
    await user.click(again.getByRole('radio', { name: '只读' }))
    await release()
    expect(again.getByRole('radio', { name: '只读' })).toBeChecked()
    expect(screen.getByText('范围已保存')).toBeInTheDocument()
  })

  it('a success does not close 断开 opened since, which can go on', async () => {
    const { user, release } = await closeWhileSaving(200)
    await user.click(card().getByRole('button', { name: '断开' }))
    const sheet = within(await screen.findByRole('dialog', { name: '断开 Claude？' }))
    expect(sheet.getByRole('button', { name: '断开' })).toBeEnabled()
    await release()
    await user.click(sheet.getByRole('button', { name: '断开' }))
    expect(await screen.findByText('已断开 Claude')).toBeInTheDocument()
  })

  it('a late answer to 断开 does not close the scope sheet opened since', async () => {
    const { user, press, open } = await openScope()
    await press('关闭面板')
    await otherDevice(READ_ONLY)
    await user.click(card().getByRole('button', { name: '断开' }))
    const { answered, release } = holdResponse('DELETE')
    await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '断开' }))
    expect(await answered).toBe(409)
    await press('关闭面板')
    await open()
    await release()
    expect(screen.getByRole('dialog', { name: 'Claude 能碰什么' })).toBeInTheDocument()
  })

  it('says it was not saved when I left the page with the sheet still open', async () => {
    const { toggle, press, router } = await openScope()
    await otherDevice(READ_ONLY)
    await toggle('示例之旅（冬）')
    const { answered, release } = holdResponse('PATCH')
    await press('保存')
    expect(await answered).toBe(409)
    await act(() => router.navigate(routes.home()))
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    await release()
    expect(screen.getByText(LATE)).toBeInTheDocument()
    expect(stored()).toMatchObject({ ...READ_ONLY, book_ids: [SAMPLE.bookId] })
  })
})

describe('ScopeSheet — 撤回', () => {
  it('puts back only what I changed, also after 还是用我的', async () => {
    const { toggle, press } = await openScope()
    await otherDevice(READ_ONLY)
    await toggle('示例之旅（冬）')
    await press('保存')
    await press('还是用我的')
    await closed()
    await press('撤回')
    expect(await screen.findByText('已改回去')).toBeInTheDocument()
    expect(stored()).toMatchObject({ ...READ_ONLY, book_ids: [SAMPLE.bookId] })
  })
})
