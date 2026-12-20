import { describe, expect, it } from 'vitest'
import type { CompareEntry, RestoreSkipped, SnapshotEntry } from '@/api/history.types'
import type { People } from '@/features/changes/describe'
import {
  breakdown,
  defaultFrom,
  displayKind,
  entryFields,
  entryKey,
  groupBySet,
  pastFinal,
  preRestoreSnapshot,
  reordered,
  skippedLine,
} from './compareView'

const people: People = { me: 'm1', members: [], book: { local_currency: 'JPY', settle_currency: 'CNY' } }

const entry = (over: Partial<CompareEntry>): CompareEntry => ({
  entity: 'item',
  entity_id: '1',
  kind: 'modify',
  title: '竹林步道',
  fields: [{ name: 'note', before: 'a', after: 'b' }],
  count: 1,
  change_set_id: null,
  actor: null,
  version: 3,
  ...over,
})

const web = { member_id: 'm2', via: 'web', ai_connection_id: null, client_name: null } as const

describe('compareView', () => {
  it('words fields old → new and leaves the sort key out, flagging a reorder instead', () => {
    const e = entry({
      fields: [
        { name: 'date', before: '2027-01-01', after: '2027-01-02' },
        { name: 'sort', before: 'a001', after: 'a009' },
      ],
    })
    expect(entryFields(e, people)).toEqual([{ key: 'date', label: '日期', before: '1/1', after: '1/2' }])
    expect(reordered(e)).toBe(true)
    expect(reordered(entry({}))).toBe(false)
    expect(reordered(entry({ kind: 'remove', fields: [{ name: 'sort', before: 'a', after: null }] }))).toBe(false)
  })

  it('shows a modify of only the date or the order as a move', () => {
    expect(displayKind(entry({ fields: [{ name: 'sort', before: 'a', after: 'b' }] }))).toBe('move')
    expect(displayKind(entry({}))).toBe('modify')
    expect(displayKind(entry({ kind: 'add', fields: [{ name: 'date', before: null, after: '2027-01-01' }] }))).toBe(
      'add',
    )
  })

  it('keys an entry by entity and id, and a day by its date', () => {
    expect(entryKey(entry({}))).toBe('item:1')
    expect(entryKey(entry({ entity: 'day', entity_id: null, date: '2027-01-02' }))).toBe('day:2027-01-02')
  })

  it('breaks the differences down: itinerary by kind, then bookings, ledger, pages, files', () => {
    const list = [
      entry({ kind: 'add' }),
      entry({ kind: 'add', entity: 'leg' }),
      entry({ kind: 'remove' }),
      entry({ fields: [{ name: 'sort', before: 'a', after: 'b' }] }),
      entry({ entity: 'booking' }),
      entry({ entity: 'expense' }),
      entry({ entity: 'transfer', kind: 'add' }),
      entry({ entity: 'journal' }),
      entry({ entity: 'attachment' }),
    ]
    expect(breakdown(list)).toBe('行程 新增 2 · 删除 1 · 挪动 1 · 预订 1 处 · 账本 2 处 · 页面 1 处 · 文件 1 处')
    expect(breakdown([])).toBe('')
  })

  it("groups differences by the comparison's change sets, in its order, with who, when and the note", () => {
    const ai = { member_id: 'm3', via: 'mcp', ai_connection_id: 'c1', client_name: 'Claude' } as const
    const a = entry({ entity_id: '1', change_set_id: 'cs1', actor: web })
    const b = entry({ entity: 'leg', entity_id: '2', change_set_id: 'cs1', actor: web })
    const c = entry({ entity_id: '3', change_set_id: null })
    const d = entry({ entity_id: '4', change_set_id: 'cs2', actor: ai })
    const sets = [
      { id: 'cs2', actor: ai, via_ai: true, summary: '排了第二天', created_at: '2026-12-29T03:40:00Z' },
      { id: 'cs1', actor: web, via_ai: false, summary: null, created_at: '2026-12-29T03:41:00Z' },
      // Referenced by nothing on screen (another day is picked): left out.
      { id: 'cs3', actor: web, via_ai: false, summary: null, created_at: '2026-12-29T03:42:00Z' },
    ]
    expect(groupBySet(sets, [a, b, c, d])).toEqual([
      { changeSetId: 'cs2', actor: ai, createdAt: '2026-12-29T03:40:00Z', summary: '排了第二天', entries: [d] },
      { changeSetId: 'cs1', actor: web, createdAt: '2026-12-29T03:41:00Z', summary: null, entries: [a, b] },
    ])
  })

  it('says why each skipped restore was skipped', () => {
    const skipped: RestoreSkipped[] = [
      { entity: 'item', entity_id: '1', date: null, reason: 'conflict' },
      { entity: 'leg', entity_id: '2', date: null, reason: 'referenced' },
      { entity: 'expense', entity_id: '3', date: null, reason: 'settled' },
    ]
    const titles: Record<string, string> = { 'item:1': '竹林步道', 'leg:2': '一条路段', 'expense:3': '晚饭' }
    expect(skippedLine(skipped, (s) => titles[entryKey(s)] ?? '')).toBe(
      '「竹林步道」之后又被改过；「一条路段」还有别的内容在用它；「晚饭」账已经结清',
    )
  })

  it('defaults "from" to the 定稿, else the earliest version', () => {
    const s = (id: string, final = false) => ({ id, is_current_final: final }) as SnapshotEntry
    expect(defaultFrom([s('new'), s('final', true), s('old')])?.id).toBe('final')
    expect(defaultFrom([s('new'), s('old')])?.id).toBe('old')
    expect(defaultFrom([])).toBeUndefined()
  })

  it('finds the snapshot a whole-version restore saved first, and tells a past 定稿', () => {
    const s = (over: Partial<SnapshotEntry>) => ({ kind: 'manual', is_current_final: false, ...over }) as SnapshotEntry
    const list = [
      s({ id: 'a', kind: 'auto_restore', change_set_id: 'cs2' }),
      s({ id: 'b', kind: 'auto_restore', change_set_id: 'cs1' }),
    ]
    expect(preRestoreSnapshot(list, 'cs1')?.id).toBe('b')
    expect(preRestoreSnapshot(list, null)).toBeUndefined()
    expect(pastFinal(s({ kind: 'final' }))).toBe(true)
    expect(pastFinal(s({ kind: 'final', is_current_final: true }))).toBe(false)
    expect(pastFinal(s({ kind: 'manual' }))).toBe(false)
  })
})
