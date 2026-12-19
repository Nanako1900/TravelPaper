/**
 * Milestone 3 shapes for history (snapshots, compare, restore) and for
 * confirming a held change set. Hand-written from data-model.md 快照 / 对比结果
 * / 组合结构 and api.md 里程碑 3, like types.ts; replaced by generated types later.
 */
import type { Actor, ChangeSet, DateString, FieldChange, Id, Money, Snapshot, Timestamp } from './types'

/** A snapshot as GET /snapshots lists it: the entity plus when it was last made the 定稿. */
export interface SnapshotEntry extends Snapshot {
  /** When it was last set as the 定稿; null if it never was. A past 定稿 keeps it. */
  final_set_at: Timestamp | null
  final_set_by_member_id: Id | null
}

/** POST /snapshots */
export interface CreateSnapshotBody {
  /** 1–40 characters. */
  name: string
  /** Also make it the 定稿 (kind `final`). Web only. */
  final?: boolean
}

/** Things a comparison is made of. `day` is a day's own fields (city, title). */
export type CompareEntity = 'item' | 'leg' | 'day' | 'booking' | 'expense' | 'page'

/** `move`: only the date or the order changed. */
export type CompareEntryKind = 'add' | 'remove' | 'modify' | 'move'

export interface CompareEntryView {
  /**
   * Stable for the same thing in any comparison: `<entity>:<entity_id>`, or
   * `day:<date>`. Send it back to restore just this one.
   */
  id: string
  entity: CompareEntity
  /** null for `day`. */
  entity_id: Id | null
  /** The day it belongs to (for removed things, the day it was on); null for bookings, ledger, pages. */
  date: DateString | null
  kind: CompareEntryKind
  /** The thing's own title as its author wrote it (the newer side, or the removed one); null for legs. */
  title: string | null
  /** `modify` and `move`: what changed, older side first. Empty for `add` and `remove`. */
  fields: FieldChange[]
  /** The latest change set that made this difference; null when unknown. */
  change_set_id: Id | null
  actor: Actor | null
  /** When `to` is `now`: the thing's current version, to send back when restoring; null if it is gone now. */
  now_version: number | null
}

export type CompareSectionKind = 'day' | 'bookings' | 'ledger' | 'pages'

export interface CompareSectionView {
  /** The date for `day`, else the same as `kind`. */
  key: string
  kind: CompareSectionKind
  entries: CompareEntryView[]
  /** Ledger only: how each person's net changes from `from` to `to`, settle currency. Positive = 应收 more. */
  balance_effects: { member_id: Id; delta: Money }[] | null
}

/** A change set an entry points at, so the page can offer "恢复这一组". */
export interface CompareChangeSet {
  id: Id
  actor: Actor
  /** The AI's own sentence, as written; null for web saves. */
  summary: string | null
  created_at: Timestamp
}

/** GET /compare (computed). */
export interface CompareResult {
  from: Id
  /** A snapshot id, or `now`. */
  to: Id | 'now'
  /** Counts over every difference, even when `via_ai_only` filtered the sections. */
  summary: {
    total: number
    via_ai: number
    by_category: Record<'items' | 'legs' | 'days' | 'bookings' | 'ledger' | 'pages', number>
  }
  /** Days in date order, then bookings, ledger, pages. Empty sections are left out. */
  sections: CompareSectionView[]
  change_sets: CompareChangeSet[]
}

export type RestoreScope = 'itinerary' | 'bookings' | 'ledger' | 'pages'

export type RestoreSkipReason = 'changed_since' | 'settled' | 'unchanged'

export interface RestoreOutcome {
  entry_id: string
  /** The thing's own title, as in the comparison. */
  title: string | null
  entity: CompareEntity
  outcome: 'restored' | 'skipped'
  /** Why it was skipped; null when restored. */
  reason: RestoreSkipReason | null
}

/** POST /compare/restore and POST /snapshots/{id}/restore. */
export interface RestoreResult {
  /** The change set the restore made (undo it with revert); null when nothing was restored. */
  change_set: ChangeSet | null
  results: RestoreOutcome[]
  /** Whole-version restore: the snapshot saved just before. null for single restores. */
  pre_snapshot_id: Id | null
}

/** One operation of a held set after confirming. */
export interface ConfirmOpOutcome {
  op_id: Id
  outcome: 'applied' | 'skipped'
  /** `changed_since`: someone changed that content after the AI read it. */
  reason: 'changed_since' | null
}

/** POST /changes/{id}/confirm */
export interface ConfirmResult {
  change_set: ChangeSet
  results: ConfirmOpOutcome[]
}
