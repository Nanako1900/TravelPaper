import { fireEvent, screen, within } from '@testing-library/react'
import { http } from 'msw'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { pngFile, useFetchUploads } from '@/features/attachments/testUtils'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { apiError } from '@/mocks/http'
import { server } from '@/mocks/server'
import { holdResponse } from '@/test/holdResponse'
import { renderApp } from '@/test/render'
import { dbItem, tripDay } from '@/test/sampleData'

type User = ReturnType<typeof renderApp>['user']
type Method = 'POST' | 'PATCH' | 'PUT'

/** An editor, open, with something of mine in it to save. */
interface Editor {
  save: HTMLElement
  /** Change it once more. */
  change: () => Promise<void>
  /** What it shows, as it stands in the body of the request. */
  shown: () => string
}

const B = SAMPLE.bookId
const day = routes.day(B, tripDay(0))

const click = async (user: User, name: string | RegExp) =>
  user.click(await screen.findByRole('button', { name }, { timeout: 5000 }))

async function openSheet(user: User, button: string | RegExp) {
  await click(user, button)
  return within(await screen.findByRole('dialog'))
}

/** Types `text` in the field; the change after that is one more character. */
async function typed(user: User, field: HTMLElement, text: string, save: HTMLElement): Promise<Editor> {
  await user.clear(field)
  await user.type(field, text)
  const input = field as HTMLInputElement
  return { save, change: () => user.type(field, '9'), shown: () => `"${input.value}"` }
}

/** A sheet with one text field to try. */
const sheetWith =
  (button: string | RegExp, label: string | RegExp, save: string, text = '示例') =>
  async (user: User) => {
    const sheet = await openSheet(user, button)
    return typed(user, sheet.getByLabelText(label), text, sheet.getByRole('button', { name: save }))
  }

/** A form on the page itself. */
const pageWith =
  (label: string, save: string, text = '示例') =>
  async (user: User) =>
    typed(user, await screen.findByRole('textbox', { name: label }), text, screen.getByRole('button', { name: save }))

const leg = () => {
  const bus = db.legs.find((l) => l.date === tripDay(2) && l.mode === 'bus')
  const title = (id?: string | null) => db.items.find((i) => i.id === id)?.title ?? ''
  return new RegExp(`^改这一段：${title(bus?.from_item_id)}.*${title(bus?.to_item_id)}`)
}

async function newItem(user: User) {
  const sheet = await openSheet(user, '加一项')
  return typed(
    user,
    sheet.getByRole('textbox', { name: '做什么' }),
    '示例',
    sheet.getByRole('button', { name: '加上' }),
  )
}

async function item(user: User) {
  const sheet = await openSheet(user, '编辑')
  return typed(
    user,
    sheet.getByRole('textbox', { name: '做什么' }),
    '示例',
    sheet.getByRole('button', { name: '保存' }),
  )
}

async function newExpense(user: User) {
  const sheet = await openSheet(user, '记一笔')
  await user.type(sheet.getByLabelText('金额'), '100')
  return typed(user, sheet.getByLabelText(/说明/), '示例', sheet.getByRole('button', { name: '记下' }))
}

async function newBook(user: User) {
  const editor = await pageWith('标题', '开一本')(user)
  fireEvent.change(screen.getByLabelText('出发'), { target: { value: '2027-03-04' } })
  fireEvent.change(screen.getByLabelText('回来'), { target: { value: '2027-03-06' } })
  return editor
}

async function photo(user: User): Promise<Editor> {
  await click(user, '配图')
  const sheet = await openSheet(user, '再加一张配图')
  await user.upload(sheet.getByLabelText('图片'), pngFile('示例.png'))
  const kind = (name: string) => sheet.getByRole<HTMLInputElement>('radio', { name })
  return {
    save: sheet.getByRole('button', { name: '保存' }),
    change: () => user.click(kind('网上的照片')),
    shown: () => (kind('网上的照片').checked ? 'external' : 'own'),
  }
}

async function restore(user: User): Promise<Editor> {
  const list = within(await screen.findByRole('region', { name: '各版' }))
  await user.click((await list.findAllByRole('button', { name: '整版恢复' }))[0] as HTMLElement)
  const sheet = within(await screen.findByRole('dialog'))
  const ledger = sheet.getByRole<HTMLInputElement>('checkbox', { name: '账本' })
  return {
    save: sheet.getByRole('button', { name: '恢复' }),
    change: () => user.click(ledger),
    shown: () => (ledger.checked ? '"ledger"' : '"pages"]'),
  }
}

async function claim(user: User): Promise<Editor> {
  await user.click(await screen.findByRole('radio', { name: /团团/ }))
  const asNew = screen.getByRole<HTMLInputElement>('radio', { name: /都不是/ })
  return {
    save: screen.getByRole('button', { name: /进入旅书/ }),
    change: () => user.click(asNew),
    shown: () => (asNew.checked ? '{}' : 'member_id'),
  }
}

async function movePhoto(user: User): Promise<Editor> {
  await click(user, '选择')
  await click(user, '选中 IMG_1001.HEIC')
  const sheet = await openSheet(user, '改归属')
  const radio = (name: string | RegExp) => sheet.getByRole<HTMLInputElement>('radio', { name })
  await user.click(radio(/第2天/))
  return {
    save: sheet.getByRole('button', { name: '移过去' }),
    change: () => user.click(radio('未归类')),
    shown: () => (radio('未归类').checked ? '"date":null' : `"date":"${tripDay(1)}"`),
  }
}

async function refund(user: User) {
  const steps = within(await screen.findByRole('group', { name: '「星原工坊的陶杯」的退税' }))
  await user.click(steps.getByRole('button', { name: '已到账' }))
  const sheet = within(await screen.findByRole('dialog'))
  const field = sheet.getByLabelText<HTMLInputElement>('实际到账金额（JPY）')
  const editor = await typed(user, field, '14', sheet.getByRole('button', { name: '已到账' }))
  return { ...editor, shown: () => `"amount":${field.value},` }
}

const EDITORS: [string, string | (() => string), Method, (user: User) => Promise<Editor>][] = [
  ['加一项', day, 'POST', newItem],
  ['改这一条', () => routes.item(B, tripDay(0), dbItem('老街散步').id), 'PATCH', item],
  ['改这一天', day, 'PATCH', sheetWith('改这一天', '城市', '保存')],
  ['这一段怎么走', routes.route(B, tripDay(2)), 'PUT', (user) => sheetWith(leg(), '备注', '保存')(user)],
  ['加一项预订', routes.bookings(B), 'POST', sheetWith('加一项', '要订什么', '加上')],
  ['改预订项', routes.bookings(B), 'PATCH', sheetWith('改「办电话卡」', '要订什么', '保存')],
  ['记一笔', routes.ledger(B), 'POST', newExpense],
  ['改这笔账', routes.ledger(B), 'PATCH', sheetWith('看「河边晚饭」', '说明', '保存')],
  ['汇率', routes.ledger(B), 'PUT', sheetWith('改 JPY 的汇率', '1 JPY 折合多少 CNY', '保存', '0.04')],
  ['退税到账', routes.taxRefunds(B), 'PATCH', refund],
  ['加一页', routes.bookPages(B), 'POST', sheetWith('加一页', '标题', '加上')],
  ['改这一页', routes.bookPages(B), 'PATCH', sheetWith('改「带什么」', '标题', '保存')],
  ['手记', routes.journal(B, tripDay(1)), 'PUT', pageWith('我的手记', '保存')],
  ['加配图', day, 'POST', photo],
  ['移动照片', routes.album(B), 'POST', movePhoto],
  ['存一版', routes.history(B), 'POST', sheetWith('存一版', '起个名字', '存下来')],
  ['整版恢复', routes.history(B), 'POST', restore],
  ['书名', routes.settings(B), 'PATCH', pageWith('书名', '保存书名')],
  ['加一个名字', routes.settings(B), 'POST', pageWith('新同行人的名字', '加一个名字')],
  ['改名字', routes.settings(B), 'PATCH', sheetWith('改「团团」的名字', '名字', '保存')],
  ['开一本', '/new', 'POST', newBook],
  ['你是哪一位', routes.claim(SAMPLE.inviteToken), 'POST', claim],
]

describe('an editor, while it is being saved', () => {
  useFetchUploads()

  let body = ''
  beforeEach(() => {
    server.events.on('request:start', ({ request }) => {
      if (request.method !== 'GET')
        void request
          .clone()
          .text()
          .then((text) => (body = text))
    })
  })
  afterEach(() => server.events.removeAllListeners())

  it.each(EDITORS)('%s shows nothing that was not sent', async (name, path, method, open) => {
    if (name === '你是哪一位') db.user = { ...db.user, display_name: '阿岚' }
    const { user } = renderApp(typeof path === 'string' ? path : path())
    const { save, change, shown } = await open(user)
    const { answered, release } = holdResponse(method)
    await user.click(save)
    expect(await answered).toBeLessThan(300)
    await change()
    const last = shown()
    expect(body).toContain(last)
    await release()
  })

  it('can be changed again after it failed', async () => {
    server.use(http.patch('*/api/v1/books/:bookId/days/:date', () => apiError('internal'), { once: true }))
    const { user } = renderApp(day)
    const { save, change, shown } = await sheetWith('改这一天', '城市', '保存')(user)
    await user.click(save)
    await screen.findByText('服务器出了点问题，过一会儿再试。')
    await change()
    expect(shown()).toBe('"示例9"')
  })
})
