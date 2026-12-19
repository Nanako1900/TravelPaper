import { describe, expect, it } from 'vitest'
import type { Actor, ChangeOp, Member } from '@/api/types'
import { actorLabel, aiSummary, entityWord, fieldLabel, formatValue, opTitle, phraseOp, phraseOps } from './describe'

const member = (id: string, name: string): Member => ({
  id,
  book_id: 'b',
  version: 1,
  created_at: '',
  updated_at: '',
  updated_by_member_id: id,
  name,
  claimed: true,
  status: 'active',
  color: 0,
  avatar_url: null,
  order: 1,
})
const people = {
  me: 'me',
  members: [member('me', '阿树'), member('he', '小禾')],
  book: { local_currency: 'JPY', settle_currency: 'CNY' },
}
const actor = (patch: Partial<Actor>): Actor => ({
  member_id: 'he',
  via: 'web',
  ai_connection_id: null,
  client_name: null,
  ...patch,
})

describe('actorLabel', () => {
  it('names people, and an AI as "someone\'s AI", never as a member', () => {
    expect(actorLabel(actor({}), people)).toBe('小禾')
    expect(actorLabel(actor({ member_id: 'me' }), people)).toBe('你')
    expect(actorLabel(actor({ via: 'mcp', client_name: 'Claude' }), people)).toBe('小禾的 AI（Claude）')
    expect(actorLabel(actor({ via: 'mcp' }), people)).toBe('小禾的 AI')
    expect(actorLabel(actor({ member_id: 'me', via: 'mcp' }), people)).toBe('你的 AI')
    expect(actorLabel(actor({ member_id: 'gone' }), people)).toBe('有人')
  })
})

describe('formatValue', () => {
  it('words every kind of value, never raw JSON', () => {
    expect(formatValue('note', null, people)).toBe('空')
    expect(formatValue('assignee_member_id', 'he', people)).toBe('小禾')
    expect(formatValue('status', 'dropped', people)).toBe('不用了')
    expect(formatValue('due_date', '2027-01-08', people)).toBe('1/8')
    expect(formatValue('time', { kind: 'range', start: '09:00', end: '10:30' }, people)).toBe('9:00–10:30')
    expect(formatValue('time', { kind: 'none' }, people)).toBe('不定时')
    expect(formatValue('paid', { amount: 14400, currency: 'JPY' }, people)).toBe('JP¥14,400')
    expect(formatValue('highlight', true, people)).toBe('是')
    expect(formatValue('minutes', 35, people)).toBe('35 分钟')
    expect(formatValue('links', [{}, {}], people)).toBe('2 项')
    expect(formatValue('transport', { from: 'a' }, people)).toBe('有改动')
  })

  it('labels fields in Chinese with a fallback', () => {
    expect(fieldLabel('due_date')).toBe('最晚哪天订')
    expect(fieldLabel('some_new_field')).toBe('其他内容')
  })

  it('names an untitled operation by its entity', () => {
    expect(opTitle({ entity: 'leg', title: null })).toBe('一条路段')
    expect(opTitle({ entity: 'item', title: '早市' })).toBe('早市')
  })
})

describe('phrasing a change without an AI sentence', () => {
  const op = (patch: Partial<ChangeOp>): ChangeOp => ({
    id: 'o',
    entity: 'item',
    entity_id: 'e',
    action: 'update',
    title: '竹林步道',
    fields: [],
    reverted: false,
    ...patch,
  })

  it('phrases one operation with its kind, title and changed fields', () => {
    expect(phraseOp(op({ fields: [{ name: 'time', before: null, after: null }] }))).toBe('改了日程「竹林步道」的时间')
    expect(phraseOp(op({ entity: 'booking', action: 'delete', title: '办电话卡' }))).toBe('删了预订「办电话卡」')
    expect(phraseOp(op({ entity: 'leg', action: 'create', title: null }))).toBe('加了一条路段')
    expect(phraseOp(op({ action: 'move' }))).toBe('挪了日程「竹林步道」')
    const day = op({ entity: 'day', entity_id: null, date: '2030-12-29', title: '到雾川' })
    expect(phraseOp({ ...day, fields: [{ name: 'city', before: '雾川', after: '星原' }] })).toBe('改了 12/29 的城市')
    expect(phraseOp({ ...day, fields: [] })).toBe('改了 12/29 这一天')
    expect(opTitle(day)).toBe('12/29 这一天')
    const journal = op({ entity: 'journal', date: '2030-12-30', title: null, fields: [] })
    expect(phraseOp({ ...journal, action: 'update' })).toBe('改了 12/30 的手记')
    expect(phraseOp({ ...journal, action: 'create' })).toBe('加了 12/30 的手记')
    expect(opTitle(journal)).toBe('12/30 的手记')
  })

  it('has a proper word for every entity and for the fields of pages, journals, attachments and transfers', () => {
    for (const entity of ['page', 'journal', 'attachment', 'transfer', 'rate', 'day']) {
      expect(entityWord(entity)).not.toBe('内容')
    }
    for (const field of [
      'body_md',
      'pinned_date',
      'filename',
      'target',
      'visibility',
      'from_member_id',
      'to_member_id',
    ]) {
      expect(fieldLabel(field)).not.toBe('其他内容')
    }
  })

  it('phrases several operations as a count with a few titles', () => {
    expect(phraseOps([op({ title: 'a' }), op({ title: 'b' }), op({ title: 'c' })])).toBe('改了 3 处：「a」、「b」等')
    expect(phraseOps([op({ title: 'a' }), op({ title: 'b' })])).toBe('改了 2 处：「a」、「b」')
    expect(phraseOps([])).toBe('改了 0 处')
  })

  it("shows only an AI's own sentence, never a server sentence on a web save", () => {
    const cs = {
      id: 'c',
      book_id: 'b',
      created_at: '',
      actor: actor({}),
      summary: 'update item',
      status: 'applied' as const,
      op_count: 1,
      pre_snapshot_id: null,
      ops: [],
    }
    expect(aiSummary(cs)).toBeNull()
    expect(aiSummary({ ...cs, actor: actor({ via: 'mcp' }), summary: '排好了第 3 天' })).toBe('排好了第 3 天')
  })
})

describe('ledger changes in words', () => {
  it('names transfers and rates', () => {
    expect(phraseOp({ entity: 'transfer', title: null, action: 'create', fields: [] })).toBe('加了一条转账')
    expect(
      phraseOp({
        entity: 'rate',
        title: 'JPY',
        action: 'update',
        fields: [{ name: 'rate', before: '0.0485', after: '0.05' }],
      }),
    ).toBe('改了汇率「JPY」的数值')
  })
})
