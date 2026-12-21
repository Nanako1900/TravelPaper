/**
 * GET /books/{id}/completeness for the mock (openapi BookCompleteness, the
 * same check as MCP check_book): per day, what is still missing, as codes and
 * ids. A simplified version of the backend's rules (docs/contract/mcp-tools.md
 * "check_book"): the stay ends of legs and the booking rules are left out.
 */
import type { components } from '@/api/schema.gen'
import type { Item } from '@/api/types'
import { daySummary, db } from './db'

type Issue = components['schemas']['CompletenessIssue']

const STATUS_WORDS = /首选|备选|待定|已订/
const clock = (i: Item) => (i.time.kind === 'exact' || i.time.kind === 'range' ? i.time.start : null)

function itemsOn(bookId: string, date: string): Item[] {
  return db.items.filter((i) => i.book_id === bookId && i.date === date).sort((a, b) => a.sort.localeCompare(b.sort))
}

function titleHasCity(title: string, city: string | null): boolean {
  if (!city) return false
  return title.split(/[\s,，、。·→\-—()（）]+/u).includes(city)
}

function candidateIssues(item: Item): Issue[] {
  const list = item.candidates ?? []
  const out: Issue[] = [{ code: 'undecided_item', item_id: item.id, decide_by: item.decide_by ?? null }]
  if (list.length < 2) out.push({ code: 'too_few_candidates', item_id: item.id })
  for (const c of list) {
    const ids = { item_id: item.id, candidate_id: c.id }
    if (!c.estimate) out.push({ code: 'missing_candidate_estimate', ...ids })
    if (c.links.length === 0) out.push({ code: 'missing_candidate_link', ...ids })
    if (!c.place?.address) out.push({ code: 'missing_candidate_address', ...ids })
    if (c.photo_ids.length === 0) out.push({ code: 'missing_candidate_photo', ...ids })
  }
  return out
}

function itemIssues(item: Item, city: string | null): Issue[] {
  const out: Issue[] = []
  const id = { item_id: item.id }
  if (item.time.kind === 'none') out.push({ code: 'missing_time', ...id })
  if (STATUS_WORDS.test(item.title)) out.push({ code: 'title_has_status', ...id })
  // Undecided: only the placeholder's time, order, legs, status words and the options.
  if (item.undecided) return [...out, ...candidateIssues(item)]
  if (item.type !== 'other' && !item.place?.address) out.push({ code: 'missing_address', ...id })
  if ((item.highlight || item.type === 'stay') && !item.photo_ids?.length)
    out.push({ code: 'missing_item_photo', ...id })
  if (titleHasCity(item.title, city)) out.push({ code: 'title_has_city', ...id })
  return out
}

export function dayIssues(bookId: string, date: string): Issue[] {
  const day = daySummary(bookId, date)
  const items = itemsOn(bookId, date)
  const out: Issue[] = []
  if (!day.city) out.push({ code: 'missing_day_city' })
  if (!day.title) out.push({ code: 'missing_day_title' })
  if (items.length === 0) out.push({ code: 'empty_day' })
  if (!day.photo_ids?.length) out.push({ code: 'missing_day_photo' })
  const legs = db.legs.filter((l) => l.book_id === bookId && l.date === date)
  items.forEach((item, k) => {
    out.push(...itemIssues(item, day.city))
    const prev = items[k - 1]
    if (!prev) return
    if (!legs.some((l) => l.from_item_id === prev.id && l.to_item_id === item.id))
      out.push({ code: 'missing_leg', from_item_id: prev.id, to_item_id: item.id })
    const a = clock(prev)
    const b = clock(item)
    if (a && b && b < a) out.push({ code: 'time_order_conflict', previous_item_id: prev.id, item_id: item.id })
  })
  return out
}
