import { z } from 'zod'
import type { LegUpsert } from '@/api/legs'
import type { Leg, LegMode } from '@/api/types'
import { copy } from '@/copy'
import { moneyInputText, parseMoney } from '@/lib/money'
import type { Gap } from './routeSequence'

const t = copy.route.legEditor

export const LEG_MODES: LegMode[] = ['walk', 'subway', 'jr', 'shinkansen', 'bus', 'taxi', 'other']

export const legSchema = z.object({
  mode: z.enum(['walk', 'subway', 'jr', 'shinkansen', 'bus', 'taxi', 'other']),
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
    minutes: v.minutes === '' ? null : Number(v.minutes),
    cost: amount === null ? null : { amount, currency },
    cost_per_person: v.costScope === 'person',
    note: v.note || null,
  }
}
