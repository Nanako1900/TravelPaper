import type {
  CompareChangeSet,
  CompareEntry,
  CompareEntryKind,
  CompareResult,
  CompareSection,
  RestoreSkipped,
  SnapshotEntry,
} from '@/api/history.types'
import type { Actor } from '@/api/types'
import type { DiffField } from '@/components/ui'
import { history as historyCopy } from '@/copy/history'
import { fieldLabel, formatValue, opTitle, type People } from '@/features/changes/describe'

const t = historyCopy.compare
const o = historyCopy.outcome

/** Stable for the same thing in any comparison: `<entity>:<entity_id>`, or `day:<date>`. */
export function entryKey(e: Pick<CompareEntry, 'entity' | 'entity_id' | 'date'> | RestoreSkipped): string {
  return e.entity === 'day' ? `day:${e.date ?? ''}` : `${e.entity}:${e.entity_id ?? ''}`
}

/** Every entry of a comparison, in page order. */
export const allEntries = (r: Pick<CompareResult, 'sections'>): CompareEntry[] => r.sections.flatMap((s) => s.entries)

/** Section keys that are not dates. */
const NAMED_SECTIONS = ['bookings', 'ledger', 'pages'] as const
export type NamedSection = (typeof NAMED_SECTIONS)[number]

/** `bookings`, `ledger`, `pages`, or null for a day (the key is its date). */
export const namedSection = (s: Pick<CompareSection, 'key'>): NamedSection | null =>
  (NAMED_SECTIONS as readonly string[]).includes(s.key) ? (s.key as NamedSection) : null

const MOVE_FIELDS = new Set(['date', 'sort'])

/** A modify that only changed the date or the order is shown as a move. */
export function displayKind(entry: CompareEntry): CompareEntryKind {
  if (entry.kind !== 'modify' || entry.fields.length === 0) return entry.kind
  return entry.fields.every((f) => MOVE_FIELDS.has(f.name)) ? 'move' : 'modify'
}

/** The changed fields of a difference, old → new, in words. The opaque sort key is not one of them. */
export function entryFields(entry: CompareEntry, people: People): DiffField[] {
  return entry.fields
    .filter((f) => f.name !== 'sort')
    .map((f) => ({
      key: f.name,
      label: fieldLabel(f.name),
      before: formatValue(f.name, f.before, people),
      after: formatValue(f.name, f.after, people),
    }))
}

/** The order within the day changed (a modify): no field line to show, so the row says so. Adds and removes list every field, sort too. */
export const reordered = (entry: CompareEntry): boolean =>
  entry.kind === 'modify' && entry.fields.some((f) => f.name === 'sort')

const ITINERARY = new Set(['item', 'leg', 'day'])
const LEDGER = new Set(['expense', 'transfer', 'rate'])
const PAGES = new Set(['page', 'journal'])

/**
 * "行程 新增 2 · 修改 4 · 预订 1 处 · 账本 1 处" — from the differences on screen,
 * so it follows the 只看 AI 改的 filter and the one-day view.
 */
export function breakdown(entries: CompareEntry[]): string {
  const b = t.breakdown
  const itinerary = entries.filter((e) => ITINERARY.has(e.entity))
  const kinds = (['add', 'remove', 'modify', 'move'] as const)
    .map((k) => [k, itinerary.filter((e) => displayKind(e) === k).length] as const)
    .filter(([, n]) => n > 0)
    .map(([k, n]) => b.count(b.kinds[k] ?? k, n))
  const parts: string[] = []
  if (kinds.length > 0) parts.push(`${b.itinerary} ${kinds.join(b.separator)}`)
  const count = (set: Set<string>) => entries.filter((e) => set.has(e.entity)).length
  const bookings = count(new Set(['booking']))
  if (bookings > 0) parts.push(b.bookings(bookings))
  if (count(LEDGER) > 0) parts.push(b.ledger(count(LEDGER)))
  if (count(PAGES) > 0) parts.push(b.pages(count(PAGES)))
  const files = count(new Set(['attachment']))
  if (files > 0) parts.push(b.attachments(files))
  return parts.join(b.separator)
}

/** The differences one change set made, with who made it, when and why, for "恢复这一组". */
export interface EntryGroup {
  changeSetId: string
  actor: Actor
  /** When the change set was started (openapi CompareChangeSet.created_at). */
  createdAt: string
  /** The AI's note on what it did; null for web changes, none written, or when part of it is not mine to see. */
  summary: string | null
  entries: CompareEntry[]
}

/**
 * The change sets behind the differences on screen, in the server's order
 * (first referenced first, openapi Compare.change_sets), each with its
 * differences. A set none of whose differences is on screen (another day
 * picked) is left out; a difference without a set (`change_set_id` null:
 * the server could not tell) belongs to none.
 */
export function groupBySet(changeSets: CompareChangeSet[], entries: CompareEntry[]): EntryGroup[] {
  return changeSets
    .map((cs) => ({
      changeSetId: cs.id,
      actor: cs.actor,
      createdAt: cs.created_at,
      summary: cs.summary,
      entries: entries.filter((e) => e.change_set_id === cs.id),
    }))
    .filter((g) => g.entries.length > 0)
}

/** How a difference is named in an outcome line: its title, its day, or "一条日程". */
export const entryTitle = (e: Pick<CompareEntry, 'entity' | 'title' | 'date'>): string =>
  opTitle({ entity: e.entity, title: e.title, date: e.date ?? null })

/** "「竹林步道」之后又被改过；「河畔旅舍 2 晚」账已经结清" */
export function skippedLine(skipped: RestoreSkipped[], titleOf: (s: RestoreSkipped) => string): string {
  return skipped.map((s) => o.item(titleOf(s), o.reason[s.reason] ?? '')).join(o.separator)
}

/** The default "from": the 定稿, else the earliest version (product design §10.3). Snapshots come newest first. */
export const defaultFrom = (snapshots: SnapshotEntry[]): SnapshotEntry | undefined =>
  snapshots.find((s) => s.is_current_final) ?? snapshots[snapshots.length - 1]

/** The snapshot a whole-version restore saved first: the `auto_restore` one tied to the restore's change set. */
export const preRestoreSnapshot = (
  snapshots: SnapshotEntry[],
  changeSetId: string | null,
): SnapshotEntry | undefined =>
  changeSetId ? snapshots.find((s) => s.kind === 'auto_restore' && s.change_set_id === changeSetId) : undefined

/** 曾是定稿: a 定稿 copy that is no longer the current one. */
export const pastFinal = (s: SnapshotEntry): boolean => s.kind === 'final' && !s.is_current_final
