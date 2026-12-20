import { describe, expect, it } from 'vitest'
import type { SnapshotEntry } from '@/api/history.types'
import { snapshotName, type NameContext } from './snapshotName'

const ctx: NameContext = {
  me: 'm1',
  members: [
    { id: 'm1', name: '阿树' },
    { id: 'm2', name: '小禾' },
  ],
  timeZone: 'Asia/Tokyo',
}

// 2026-12-18 13:30 UTC = 12/18 22:30 in Tokyo.
const at = '2026-12-18T13:30:00Z'
const snap = (kind: SnapshotEntry['kind'], over: Partial<SnapshotEntry> = {}) => ({
  kind,
  name: null,
  created_at: at,
  created_by_member_id: null,
  ...over,
})

describe('snapshotName', () => {
  it('keeps a given name', () => {
    expect(snapshotName(snap('manual', { name: '订完酒店' }), ctx)).toBe('订完酒店')
    expect(snapshotName(snap('final', { name: '大家都同意了' }), ctx)).toBe('大家都同意了')
  })

  it('names automatic versions from their cause and time, in the book’s zone', () => {
    expect(snapshotName(snap('auto_ai', { created_by_member_id: 'm2' }), ctx)).toBe('小禾的 AI 改动前 · 12/18 22:30')
    expect(snapshotName(snap('auto_ai', { created_by_member_id: 'm1' }), ctx)).toBe('你的 AI 改动前 · 12/18 22:30')
    expect(snapshotName(snap('auto_daily'), ctx)).toBe('12/18 当天第一次改动前')
    expect(snapshotName(snap('auto_restore'), ctx)).toBe('恢复前 · 12/18 22:30')
    expect(snapshotName(snap('auto_import'), ctx)).toBe('导入前 · 12/18 22:30')
    expect(snapshotName(snap('final'), ctx)).toBe('定稿 · 12/18')
  })
})
