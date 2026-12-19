/**
 * Change history of the 示例之旅, for the 动态 page: what each fixture change
 * set did, operation by operation, so the mock can show its diff and really
 * revert it. All fictional.
 *
 *  - dayThreeAi    小禾's AI wrote the routes of day 3 (5 operations, applied)
 *  - bambooManual  阿树 changed 竹林步道's time by hand (applied)
 *  - morningAi     阿树's AI re-timed day 2, before the 定稿; its 竹林步道 operation
 *                  was changed again later, so reverting it is skipped
 *  - heldMine      阿树's AI, waiting for 阿树 to confirm
 *  - heldHe        小禾's AI, waiting for 小禾 to confirm
 */
import type { ChangeSet, ItemTime } from '@/api/types'
import { uuid } from '../ids'

export const SAMPLE_CHANGES = {
  dayThreeAi: uuid(0x501),
  bambooManual: uuid(0x502),
  morningAi: uuid(0x503),
  heldMine: uuid(0x504),
  heldHe: uuid(0x505),
} as const

const item = (n: number) => uuid(0x200 + n)
const leg = (n: number) => uuid(0x300 + n)
const exact = (start: string): ItemTime => ({ kind: 'exact', start })

/** A change set as stored: its operations live in the mock db (db.ops / db.held). */
export type StoredChangeSet = Omit<ChangeSet, 'ops'>

export type ChangeOpCollection = 'items' | 'legs' | 'bookings'

/**
 * One operation of a fixture change set, relative to the seeded entity:
 *  - applied sets: `before` is what the entity looked like before (patched over
 *    its seeded state); `null` means the set created it.
 *  - held sets: `after` is what the set would make of it; `null` deletes it.
 */
export interface ChangeOpSeed {
  changeSetId: string
  collection: ChangeOpCollection
  id: string
  before?: Record<string, unknown> | null
  after?: Record<string, unknown> | null
}

export const CHANGE_OP_SEEDS: ChangeOpSeed[] = [
  { changeSetId: SAMPLE_CHANGES.dayThreeAi, collection: 'legs', id: leg(4), before: null },
  { changeSetId: SAMPLE_CHANGES.dayThreeAi, collection: 'legs', id: leg(5), before: null },
  { changeSetId: SAMPLE_CHANGES.dayThreeAi, collection: 'items', id: item(9), before: { time: exact('10:30') } },
  { changeSetId: SAMPLE_CHANGES.dayThreeAi, collection: 'items', id: item(11), before: { time: exact('15:00') } },
  { changeSetId: SAMPLE_CHANGES.dayThreeAi, collection: 'items', id: item(12), before: { time: exact('16:30') } },
  { changeSetId: SAMPLE_CHANGES.bambooManual, collection: 'items', id: item(7), before: { time: exact('14:00') } },
  {
    changeSetId: SAMPLE_CHANGES.morningAi,
    collection: 'items',
    id: item(5),
    before: { time: { kind: 'period', label: '下午' } },
  },
  { changeSetId: SAMPLE_CHANGES.morningAi, collection: 'items', id: item(7), before: { time: exact('15:00') } },
  { changeSetId: SAMPLE_CHANGES.heldMine, collection: 'items', id: item(17), after: { time: exact('09:00') } },
  { changeSetId: SAMPLE_CHANGES.heldMine, collection: 'items', id: item(19), after: null },
  {
    changeSetId: SAMPLE_CHANGES.heldHe,
    collection: 'items',
    id: item(16),
    after: { note: '带件厚外套，再带一壶热水' },
  },
]

function stamp(now: Date, minutesAgo: number): string {
  return new Date(now.getTime() - minutesAgo * 60_000).toISOString()
}

/** The change sets added on top of the two in sampleTrip's history. */
export function extraChangeSets(bookId: string, now: Date, m: { me: string; he: string }): StoredChangeSet[] {
  const ai = (member: string, n: number) => ({
    member_id: member,
    via: 'mcp' as const,
    ai_connection_id: uuid(n),
    client_name: 'Claude',
  })
  return [
    {
      id: SAMPLE_CHANGES.morningAi,
      book_id: bookId,
      // Older than the 定稿, so the 和定稿相比 counts on 今天 stay the same.
      created_at: stamp(now, 3000),
      actor: ai(m.me, 0x702),
      summary: '把雾川一日的博物馆挪到上午，竹林步道改到下午三点',
      status: 'applied',
      op_count: 2,
      pre_snapshot_id: null,
    },
    {
      id: SAMPLE_CHANGES.heldMine,
      book_id: bookId,
      created_at: stamp(now, 30),
      actor: ai(m.me, 0x702),
      summary: '最后一天的早市改到 9 点，删了买点心那条',
      status: 'held',
      op_count: 2,
      pre_snapshot_id: null,
    },
    {
      id: SAMPLE_CHANGES.heldHe,
      book_id: bookId,
      created_at: stamp(now, 90),
      actor: ai(m.he, 0x701),
      summary: '给看星星那条加了一句备注',
      status: 'held',
      op_count: 1,
      pre_snapshot_id: null,
    },
  ]
}
