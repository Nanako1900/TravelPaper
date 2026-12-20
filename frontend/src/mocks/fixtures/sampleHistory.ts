/**
 * Milestone 3 fixture for the 示例之旅: one more AI change set (older than
 * everything in sampleChanges, so 动态's first page stays the same), the
 * snapshots, and 阿树's AI connections. All fictional; the AI client names are
 * invented.
 *
 *  - hotelAi   小禾's AI turned the 河畔旅舍 order into a booked booking and an
 *              expense (touches bookings and the ledger)
 *
 * Snapshots, newest first (their content is not written here: the mock db
 * rebuilds each one from the change history, see mocks/compare.ts):
 *  - beforeDayThree  auto_ai before 小禾's AI wrote day 3's routes
 *  - final           the current 定稿 "出发前定稿" (set by 小禾)
 *  - daily           auto_daily, before the first change that day
 *  - pastFinal       an earlier 定稿 "第一版定稿": set-final copies a version
 *                    into a new `final` snapshot, here of hotelsBooked
 *  - hotelsBooked    manual "订完酒店"
 *  - beforeHotel     auto_ai before hotelAi
 */
import type { AiConnection } from '@/api/ai.types'
import type { SnapshotEntry } from '@/api/history.types'
import type { Actor } from '@/api/types'
import type { Collection } from '../db'
import { uuid } from '../ids'
import type { ChangeOpSeed, StoredChangeSet } from './sampleChanges'

export const SAMPLE_HISTORY = {
  hotelAi: uuid(0x506),
  snapshots: {
    final: uuid(0x601),
    beforeDayThree: uuid(0x602),
    hotelsBooked: uuid(0x603),
    beforeHotel: uuid(0x604),
    daily: uuid(0x605),
    pastFinal: uuid(0x606),
  },
  /** The AI connection ids the fixture change sets carry. */
  connections: { mine: uuid(0x702), his: uuid(0x701), myReader: uuid(0x703) },
} as const

/** A snapshot as the mock stores it (mutable): `diff_to_now` is computed on every read. */
export type StoredSnapshot = { -readonly [K in Exclude<keyof SnapshotEntry, 'diff_to_now'>]: SnapshotEntry[K] }

/** Like ChangeOpSeed, but for any collection (here: the ledger too). */
export type HistoryOpSeed = Omit<ChangeOpSeed, 'collection'> & { collection: Collection }

const BOOKING_HOTEL_A = uuid(0x401)
const EXPENSE_HOTEL_A = uuid(0x801)

export const HISTORY_OP_SEEDS: HistoryOpSeed[] = [
  {
    changeSetId: SAMPLE_HISTORY.hotelAi,
    collection: 'bookings',
    id: BOOKING_HOTEL_A,
    before: { status: 'todo', paid: null, confirmation_no: null, expense_id: null },
  },
  { changeSetId: SAMPLE_HISTORY.hotelAi, collection: 'expenses', id: EXPENSE_HOTEL_A, before: null },
]

const stamp = (now: Date, minutesAgo: number) => new Date(now.getTime() - minutesAgo * 60_000).toISOString()

const hisAi: Actor = {
  member_id: uuid(0x102),
  via: 'mcp',
  ai_connection_id: SAMPLE_HISTORY.connections.his,
  client_name: 'Claude',
}

/** Change sets added for milestone 3. Older than 5020 minutes, below sampleChanges' sets in 动态. */
export function historyChangeSets(bookId: string, now: Date): StoredChangeSet[] {
  return [
    {
      id: SAMPLE_HISTORY.hotelAi,
      book_id: bookId,
      created_at: stamp(now, 5400),
      actor: hisAi,
      summary: '把河畔旅舍的订单截图整理好了：预订标为已订，实付 ¥36,000 记进账本，共 2 处',
      status: 'applied',
      op_count: 2,
      pre_snapshot_id: SAMPLE_HISTORY.snapshots.beforeHotel,
    },
  ]
}

export function sampleSnapshots(bookId: string, now: Date, m: { me: string; he: string }): StoredSnapshot[] {
  const s = SAMPLE_HISTORY.snapshots
  const base = { book_id: bookId, is_current_final: false }
  return [
    {
      ...base,
      id: s.beforeDayThree,
      created_at: stamp(now, 601),
      kind: 'auto_ai',
      name: null,
      created_by_member_id: m.he,
      change_set_id: uuid(0x501),
    },
    {
      ...base,
      id: s.final,
      created_at: stamp(now, 2880),
      kind: 'final',
      name: '出发前定稿',
      created_by_member_id: m.he,
      change_set_id: null,
      is_current_final: true,
    },
    {
      ...base,
      id: s.daily,
      created_at: stamp(now, 3001),
      kind: 'auto_daily',
      name: null,
      created_by_member_id: null,
      change_set_id: null,
    },
    {
      ...base,
      id: s.hotelsBooked,
      created_at: stamp(now, 5300),
      kind: 'manual',
      name: '订完酒店',
      created_by_member_id: m.me,
      change_set_id: null,
    },
    {
      ...base,
      id: s.pastFinal,
      created_at: stamp(now, 5290),
      kind: 'final',
      name: '第一版定稿',
      created_by_member_id: m.me,
      change_set_id: null,
    },
    {
      ...base,
      id: s.beforeHotel,
      created_at: stamp(now, 5401),
      kind: 'auto_ai',
      name: null,
      created_by_member_id: m.he,
      change_set_id: SAMPLE_HISTORY.hotelAi,
    },
  ]
}

/** 阿树's own connections (GET /me/ai-connections lists only the viewer's). */
export function sampleAiConnections(bookId: string, now: Date): AiConnection[] {
  return [
    {
      id: SAMPLE_HISTORY.connections.mine,
      version: 1,
      client_name: 'Claude',
      book_ids: [bookId],
      access: 'write',
      can_create_books: true,
      hold_changes: false,
      created_at: stamp(now, 8000),
      updated_at: stamp(now, 8000),
      last_used_at: stamp(now, 30),
    },
    {
      id: SAMPLE_HISTORY.connections.myReader,
      version: 1,
      client_name: '灯塔笔记',
      book_ids: [],
      access: 'read',
      can_create_books: false,
      hold_changes: false,
      created_at: stamp(now, 1500),
      updated_at: stamp(now, 1500),
      last_used_at: null,
    },
  ]
}
