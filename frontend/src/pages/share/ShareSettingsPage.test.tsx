import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import { SAMPLE_BOOK } from '@/mocks/fixtures/sampleBook'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { server } from '@/mocks/server'
import { renderApp } from '@/test/render'

const path = routes.shareSettings(SAMPLE.bookId)
const share = () => {
  const s = db.shares.get(SAMPLE.bookId)
  if (!s) throw new Error('fixture share')
  return s
}
const publicStatus = async (token: string) => (await fetch(`http://localhost/api/v1/public/books/${token}`)).status

describe('ShareSettingsPage', () => {
  it('shows the link, what is always in and what never is, and copies the link', async () => {
    const { user } = renderApp(path)
    const link = await screen.findByLabelText('链接')
    expect(link).toHaveValue(`${location.origin}/s/${SAMPLE_BOOK.shareToken}`)
    expect(screen.getByText('封面、总览、每一天的安排、自由页面、自己拍的配图')).toBeInTheDocument()
    for (const never of [
      '账目明细和个人花费',
      '待整理的图片',
      '网上的图和 AI 生成的图',
      '还没定下的备选',
      '确认号、预约号和订单号',
      '附件和凭证',
      '账号信息',
      '动态和历史',
    ]) {
      expect(screen.getByText(never)).toBeInTheDocument()
    }
    expect(screen.getByRole('switch', { name: '住处的名字和地址' })).toHaveAttribute('aria-checked', 'false')
    await user.click(screen.getByRole('button', { name: '复制链接' }))
    expect(await screen.findByText('链接已复制。')).toBeInTheDocument()
    expect(await navigator.clipboard.readText()).toContain(`/s/${SAMPLE_BOOK.shareToken}`)
  })

  it('switches a part on with If-Match, then undoes it', async () => {
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('switch', { name: '住处的名字和地址' }))
    await waitFor(() => expect(share().include.stay_names).toBe(true))
    expect(share().version).toBe(2)
    expect(screen.getByRole('switch', { name: '住处的名字和地址' })).toHaveAttribute('aria-checked', 'true')
    await user.click(await screen.findByRole('button', { name: '撤回' }))
    await waitFor(() => expect(share().include.stay_names).toBe(false))
  })

  it('rotates the link: the old one stops working at once', async () => {
    const { user } = renderApp(path)
    await screen.findByLabelText('链接')
    expect(await publicStatus(SAMPLE_BOOK.shareToken)).toBe(200)
    await user.click(screen.getByRole('button', { name: '换一个新链接' }))
    expect(await screen.findByText('已换成新链接，旧链接打不开了')).toBeInTheDocument()
    const token = share().token
    expect(token).not.toBe(SAMPLE_BOOK.shareToken)
    expect(screen.getByLabelText('链接')).toHaveValue(`${location.origin}/s/${token}`)
    expect(await publicStatus(SAMPLE_BOOK.shareToken)).toBe(404)
    expect(await publicStatus(token ?? '')).toBe(200)
    // Not undoable: the toast has no 撤回.
    expect(screen.queryByRole('button', { name: '撤回' })).not.toBeInTheDocument()
  })

  it('turns the link off, and on again with a new address', async () => {
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('switch', { name: '打开只读链接' }))
    expect(await screen.findByText('只读链接现在是关着的。')).toBeInTheDocument()
    expect(await publicStatus(SAMPLE_BOOK.shareToken)).toBe(404)
    await user.click(screen.getByRole('switch', { name: '打开只读链接' }))
    const link = await screen.findByLabelText('链接')
    expect(link).not.toHaveValue(`${location.origin}/s/${SAMPLE_BOOK.shareToken}`)
  })

  it('can stop at the 定稿', async () => {
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('radio', { name: '停在定稿' }))
    await waitFor(() => expect(share().mode).toBe('final'))
    expect(screen.getByText('改到一半的内容不会被看到')).toBeInTheDocument()
  })

  it('shows who changed the settings meanwhile, and can keep mine', async () => {
    const { user } = renderApp(path)
    await screen.findByLabelText('链接')
    Object.assign(share(), { version: 2, updated_by_member_id: SAMPLE.members.he, mode: 'final' })
    await user.click(screen.getByRole('switch', { name: '退税合计' }))
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('小禾刚改过这条')
    await user.click(within(alert).getByRole('button', { name: '还是用我的' }))
    await waitFor(() => expect(share().include.tax_refunds).toBe(true))
    expect(share().mode).toBe('final')
  })

  it('has no switch for 手记: they are never shared', async () => {
    renderApp(path)
    await screen.findByLabelText('链接')
    expect(screen.queryByRole('switch', { name: '手记' })).not.toBeInTheDocument()
    expect(screen.getByText('手记')).toBeInTheDocument()
  })

  it('saves the first time with If-Match "0", merging include key by key', async () => {
    db.shares.delete(SAMPLE.bookId)
    const sent: { ifMatch: string | null; body: unknown }[] = []
    server.events.on('request:start', ({ request }) => {
      if (request.method === 'PUT' && request.url.endsWith('/share'))
        void request
          .clone()
          .json()
          .then((body: unknown) => sent.push({ ifMatch: request.headers.get('If-Match'), body }))
    })
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('switch', { name: '住处的名字和地址' }))
    await waitFor(() => expect(share().include.stay_names).toBe(true))
    expect(sent[0]).toEqual({ ifMatch: '"0"', body: { include: { stay_names: true } } })
    expect(share()).toMatchObject({ version: 1, enabled: false, include: { ledger: false, journals: false } })
    server.events.removeAllListeners()
  })

  it('cannot stop at the 定稿 while there is none', async () => {
    db.snapshots = db.snapshots.map((s) => ({ ...s, is_current_final: false }))
    renderApp(path)
    expect(await screen.findByRole('radio', { name: '停在定稿' })).toBeDisabled()
    expect(screen.getByText('还没有定稿，先在历史里定一版。')).toBeInTheDocument()
  })

  it('sets a last day: the link stops at the end of that day in the book’s timezone', async () => {
    const { user } = renderApp(path)
    const input = await screen.findByLabelText('到哪天为止')
    fireEvent.change(input, { target: { value: '2099-12-31' } })
    await waitFor(() => expect(share().expires_on).toBe('2099-12-31'))
    expect(share().expires_at).toBe('2099-12-31T15:00:00Z')
    await user.click(screen.getByRole('button', { name: '不设到期' }))
    await waitFor(() => expect(share()).toMatchObject({ expires_on: null, expires_at: null }))
  })
})
