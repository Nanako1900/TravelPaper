import { describe, expect, it } from 'vitest'
import type { CompareEntryView, RestoreOutcome, SnapshotEntry } from '@/api/history.types'
import type { People } from '@/features/changes/describe'
import {
  breakdown,
  defaultFrom,
  entriesBySet,
  entryFields,
  reordered,
  restoreTargets,
  skippedLine,
} from './compareView'

const people: People = { me: 'm1', members: [], book: { local_currency: 'JPY', settle_currency: 'CNY' } }

const entry = (over: Partial<CompareEntryView>): CompareEntryView => ({
  id: 'item:1',
  entity: 'item',
  entity_id: '1',
  date: '2027-01-01',
  kind: 'modify',
  title: '竹林步道',
  fields: [],
  change_set_id: null,
  actor: null,
  now_version: 3,
  ...over,
})

describe('compareView', () => {
  it('words fields old → new and leaves the sort key out, flagging a reorder instead', () => {
    const e = entry({
      kind: 'move',
      fields: [
        { name: 'date', before: '2027-01-01', after: '2027-01-02' },
        { name: 'sort', before: 'a001', after: 'a009' },
      ],
    })
    expect(entryFields(e, people)).toEqual([{ key: 'date', label: '日期', before: '1/1', after: '1/2' }])
    expect(reordered(e)).toBe(true)
    expect(reordered(entry({}))).toBe(false)
  })

  it('breaks the differences down: itinerary by kind, then bookings, ledger, pages', () => {
    const list = [
      entry({ kind: 'add' }),
      entry({ kind: 'add', entity: 'leg' }),
      entry({ kind: 'remove' }),
      entry({ kind: 'move' }),
      entry({ entity: 'booking' }),
      entry({ entity: 'expense' }),
      entry({ entity: 'expense', kind: 'add' }),
    ]
    expect(breakdown(list)).toBe('行程 新增 2 · 删除 1 · 挪动 1 · 预订 1 处 · 账本 2 处')
    expect(breakdown([])).toBe('')
  })

  it('groups differences by the change set that made them and sends their versions to restore', () => {
    const a = entry({ id: 'item:1', change_set_id: 'cs1' })
    const b = entry({ id: 'leg:2', change_set_id: 'cs1', now_version: null })
    const c = entry({ id: 'item:3', change_set_id: null })
    expect(entriesBySet([a, b, c]).get('cs1')).toEqual([a, b])
    expect(restoreTargets([a, b])).toEqual([
      { id: 'item:1', version: 3 },
      { id: 'leg:2', version: null },
    ])
  })

  it('says why each skipped restore was skipped', () => {
    const results: RestoreOutcome[] = [
      { entry_id: 'item:1', title: '竹林步道', entity: 'item', outcome: 'skipped', reason: 'changed_since' },
      { entry_id: 'leg:2', title: null, entity: 'leg', outcome: 'skipped', reason: 'unchanged' },
      { entry_id: 'expense:3', title: '晚饭', entity: 'expense', outcome: 'skipped', reason: 'settled' },
      { entry_id: 'item:4', title: '早市', entity: 'item', outcome: 'restored', reason: null },
    ]
    expect(skippedLine(results, () => '一条路段')).toBe(
      '「竹林步道」之后又被改过；「一条路段」已经和那一版一样了；「晚饭」账已经结清',
    )
  })

  it('defaults "from" to the 定稿, else the earliest version', () => {
    const s = (id: string, final = false) => ({ id, is_current_final: final }) as SnapshotEntry
    expect(defaultFrom([s('new'), s('final', true), s('old')])?.id).toBe('final')
    expect(defaultFrom([s('new'), s('old')])?.id).toBe('old')
    expect(defaultFrom([])).toBeUndefined()
  })
})
