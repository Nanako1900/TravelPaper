import { z } from 'zod'
import type { LegUpsert } from '@/api/legs'
import type { Leg, LegMode } from '@/api/types'
import { copy } from '@/copy'
import { sameValue } from '@/lib/equal'
import { moneyInputText, parseMoney } from '@/lib/money'
import type { Gap } from './routeSequence'

const t = copy.route.legEditor

export const LEG_MODES = [
  'walk',
  'metro',
  'train',
  'high_speed_rail',
  'bus',
  'tram',
  'taxi',
  'car',
  'ferry',
  'flight',
  'bike',
  'other',
] as const satisfies readonly LegMode[]

/** openapi LegLine: at most 100 characters. */
const LINE_MAX = 100

export const legSchema = z.object({
  mode: z.enum(LEG_MODES),
  line: z
    .string()
    .trim()
    .refine((v) => [...v].length <= LINE_MAX, t.lineTooLong),
  minutes: z
    .string()
    .trim()
    .refine((v) => v === '' || (/^\d{1,4}$/.test(v) && Number(v) <= 1440), t.minutesInvalid),
  cost: z.string().trim(),
  costScope: z.enum(['person', 'total']),
  note: z.string().trim().max(500, t.noteTooLong),
})

export type LegFormValues = z.infer<typeof legSchema>

export function toLegValues(leg: Leg | null): LegFormValues {
  return {
    mode: leg?.mode ?? 'walk',
    line: leg?.line ?? '',
    minutes: leg?.minutes === null || leg?.minutes === undefined ? '' : String(leg.minutes),
    cost: moneyInputText(leg?.cost ?? null),
    costScope: leg?.cost_per_person ? 'person' : 'total',
    note: leg?.note ?? '',
  }
}

/** The PUT body; null when the cost does not parse (the form shows an error). */
export function toLegUpsert(v: LegFormValues, gap: Gap, date: string, currency: string): LegUpsert | null {
  const amount = v.cost ? parseMoney(v.cost, currency) : null
  if (v.cost && amount === null) return null
  return {
    date,
    from_item_id: gap.from?.id ?? null,
    to_item_id: gap.to?.id ?? null,
    mode: v.mode,
    line: v.line.trim() || null,
    minutes: v.minutes === '' ? null : Number(v.minutes),
    cost: amount === null ? null : { amount, currency },
    cost_per_person: v.costScope === 'person',
    note: v.note.trim() || null,
  }
}

/** What counts as one field: an amount and 每人 / 合计 only mean something together (as in the app). */
const FIELDS = [['line'], ['minutes'], ['cost', 'cost_per_person'], ['note']] as const

/**
 * The PUT body that writes only what I changed (`mine` against `seen`, the leg
 * the form was filled from; null = an empty form) onto `on`, the leg as it is
 * now. The rest is left out and keeps its stored value, except `mode`, which
 * PUT always needs. null when I changed nothing.
 */
export function onlyMine(mine: LegUpsert, seen: Leg | null, gap: Gap, on: Leg): LegUpsert | null {
  const before = toLegValues(seen)
  const old = toLegUpsert(before, gap, mine.date, seen?.cost?.currency ?? '')
  // In a form that was empty, a field without a value is one I did not fill in (每人 alone says nothing).
  const changed = (f: (typeof FIELDS)[number]) =>
    seen ? f.some((k) => !sameValue(mine[k], old?.[k])) : mine[f[0]] !== null
  const keys = FIELDS.filter(changed).flat()
  const sameMode = mine.mode === before.mode
  if (keys.length === 0 && sameMode) return null
  const { date, from_item_id, to_item_id } = mine
  const mode = sameMode ? on.mode : mine.mode
  return { date, from_item_id, to_item_id, mode, ...Object.fromEntries(keys.map((k) => [k, mine[k]])) }
}
