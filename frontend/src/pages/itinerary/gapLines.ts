import type { CompletenessIssue } from '@/api/completeness'
import type { Item } from '@/api/types'
import { routes } from '@/app/paths'
import { completeness as t } from '@/copy/completeness'
import { formatMonthDay } from '@/lib/time'

/** Where a line leads: a page, the day's own editor, or the day's 配图 above. */
export type GapTarget = { kind: 'link'; to: string } | { kind: 'editDay' } | { kind: 'dayPhoto' } | { kind: 'addItem' }

export interface GapLine {
  key: string
  text: string
  target: GapTarget
}

const DAY_CODES = new Set(['missing_day_city', 'missing_day_title', 'missing_day_photo', 'empty_day'])

/**
 * The day's gaps (openapi CompletenessIssue) in words, each with where to go
 * to fill it: an item's detail, the day's editor, the day's 配图, or 这一天怎么走
 * for a missing leg. A code this build does not know gets a plain line to the
 * day's first item it names, or the day.
 */
export function gapLines(bookId: string, date: string, issues: CompletenessIssue[], items: Item[]): GapLine[] {
  const byId = new Map(items.map((i) => [i.id, i]))
  const title = (id: string | null | undefined) => {
    if (id === null) return t.stay
    const item = id ? byId.get(id) : undefined
    return item ? t.quote(item.title) : t.someItem
  }
  const toItem = (id: string | null | undefined): GapTarget =>
    id && byId.has(id)
      ? { kind: 'link', to: routes.item(bookId, date, id) }
      : { kind: 'link', to: routes.day(bookId, date) }

  return issues.map((issue, n): GapLine => {
    const key = `${issue.code}-${n}`
    const raw = issue as { code: string; item_id?: string; candidate_id?: string }
    if (DAY_CODES.has(issue.code)) {
      const text = t.codes[issue.code]?.('', '') ?? t.unknown
      const target: GapTarget =
        issue.code === 'missing_day_photo'
          ? { kind: 'dayPhoto' }
          : issue.code === 'empty_day'
            ? { kind: 'addItem' }
            : { kind: 'editDay' }
      return { key, text, target }
    }
    switch (issue.code) {
      case 'missing_leg':
        return {
          key,
          text: t.missingLeg(title(issue.from_item_id), title(issue.to_item_id)),
          target: { kind: 'link', to: routes.route(bookId, date) },
        }
      case 'time_order_conflict':
        return {
          key,
          text: t.codes.time_order_conflict?.(title(issue.item_id), title(issue.previous_item_id)) ?? t.unknown,
          target: toItem(issue.item_id),
        }
      case 'undecided_item':
        return {
          key,
          text: t.undecided(title(issue.item_id), issue.decide_by ? formatMonthDay(issue.decide_by) : null),
          target: toItem(issue.item_id),
        }
    }
    const words = t.codes[raw.code]
    if (!words) return { key, text: t.unknown, target: toItem(raw.item_id) }
    const item = raw.item_id ? byId.get(raw.item_id) : undefined
    const option = raw.candidate_id ? item?.candidates?.find((c) => c.id === raw.candidate_id) : undefined
    const what = option && item ? t.candidateOf(t.quote(item.title), option.name) : title(raw.item_id)
    return { key, text: words(what, ''), target: toItem(raw.item_id) }
  })
}
