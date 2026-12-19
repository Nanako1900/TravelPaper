import type { CompareEntryView, CompareResult, RestoreOutcome, SnapshotEntry } from '@/api/history.types'
import type { DiffField } from '@/components/ui'
import { copy } from '@/copy'
import { fieldLabel, formatValue, type People } from '@/features/changes/describe'

const t = copy.history.compare
const o = copy.history.outcome

/** Every entry of a comparison, in page order. */
export const allEntries = (r: Pick<CompareResult, 'sections'>): CompareEntryView[] =>
  r.sections.flatMap((s) => s.entries)

/** The changed fields of a difference, old → new, in words. The opaque sort key is not one of them. */
export function entryFields(entry: CompareEntryView, people: People): DiffField[] {
  return entry.fields
    .filter((f) => f.name !== 'sort')
    .map((f) => ({
      key: f.name,
      label: fieldLabel(f.name),
      before: formatValue(f.name, f.before, people),
      after: formatValue(f.name, f.after, people),
    }))
}

/** Only the order within the day changed: no field line to show, so the row says so. */
export const reordered = (entry: CompareEntryView): boolean => entry.fields.some((f) => f.name === 'sort')

/**
 * "行程 新增 2 · 修改 4 · 预订 1 处 · 账本 1 处" — from the differences on screen,
 * so it follows the 只看 AI 改的 filter and the one-day view.
 */
export function breakdown(entries: CompareEntryView[]): string {
  const b = t.breakdown
  const itinerary = entries.filter((e) => e.entity === 'item' || e.entity === 'leg' || e.entity === 'day')
  const kinds = (['add', 'remove', 'modify', 'move'] as const)
    .map((k) => [k, itinerary.filter((e) => e.kind === k).length] as const)
    .filter(([, n]) => n > 0)
    .map(([k, n]) => b.count(b.kinds[k] ?? k, n))
  const parts: string[] = []
  if (kinds.length > 0) parts.push(`${b.itinerary} ${kinds.join(b.separator)}`)
  const count = (entity: CompareEntryView['entity']) => entries.filter((e) => e.entity === entity).length
  if (count('booking') > 0) parts.push(b.bookings(count('booking')))
  if (count('expense') > 0) parts.push(b.ledger(count('expense')))
  if (count('page') > 0) parts.push(b.pages(count('page')))
  return parts.join(b.separator)
}

/** The differences each change set made, for "恢复这一组". */
export function entriesBySet(entries: CompareEntryView[]): Map<string, CompareEntryView[]> {
  const map = new Map<string, CompareEntryView[]>()
  for (const e of entries) {
    if (!e.change_set_id) continue
    map.set(e.change_set_id, [...(map.get(e.change_set_id) ?? []), e])
  }
  return map
}

/** What to send to restore these differences: each with the version seen now. */
export const restoreTargets = (entries: CompareEntryView[]) =>
  entries.map((e) => ({ id: e.id, version: e.now_version }))

/** "「竹林步道」之后又被改过；「河畔旅舍 2 晚」账已经结清" */
export function skippedLine(results: RestoreOutcome[], untitled: (entity: string) => string): string {
  return results
    .filter((r) => r.outcome === 'skipped')
    .map((r) => o.item(r.title || untitled(r.entity), o.reason[r.reason ?? 'unchanged'] ?? ''))
    .join(o.separator)
}

/** The default "from": the 定稿, else the earliest version (product design §10.3). Snapshots come newest first. */
export const defaultFrom = (snapshots: SnapshotEntry[]): SnapshotEntry | undefined =>
  snapshots.find((s) => s.is_current_final) ?? snapshots[snapshots.length - 1]
