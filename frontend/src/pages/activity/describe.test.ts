import { describe, expect, it } from 'vitest'
import type { Actor, Member } from '@/api/types'
import { actorLabel, fieldLabel, formatValue, opTitle } from './describe'

const member = (id: string, name: string): Member => ({
  id,
  book_id: 'b',
  version: 1,
  created_at: '',
  updated_at: '',
  name,
  claimed: true,
  status: 'active',
  color: 0,
  avatar_url: null,
  order: 1,
})
const people = { me: 'me', members: [member('me', '阿树'), member('he', '小禾')] }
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
    expect(opTitle({ entity: 'legs', title: '' })).toBe('一条路段')
    expect(opTitle({ entity: 'items', title: '早市' })).toBe('早市')
  })
})
