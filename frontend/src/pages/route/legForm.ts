import { z } from 'zod'
import type { LegUpsert } from '@/api/legs'
import type { Leg, LegMode } from '@/api/types'
import { copy } from '@/copy'
import { currencyDecimals, minorToDecimalString } from '@/lib/money'
import type { Gap } from './routeSequence'

const t = copy.route.legEditor

export const LEG_MODES: LegMode[] = ['walk', 'subway', 'jr', 'shinkansen', 'bus', 'taxi', 'other']

/**
 * "12.50" → 1250 for CNY, "230" → 230 for JPY. Exact: digits are joined as a
 * string, never multiplied as a float (AGENTS.md 红线 8). null when malformed
 * or with more decimals than the currency has.
 */
export function parseMinor(input: string, currency: string): number | null {
  const m = /^(\d{1,9})(?:\.(\d+))?$/.exec(input.trim().replace(/,/g, ''))
  if (!m) return null
  const digits = currencyDecimals(currency)
  const frac = m[2] ?? ''
  if (frac.length > digits) return null
  const n = Number(`${m[1]}${frac.padEnd(digits, '0')}`)
  return Number.isSafeInteger(n) ? n : null
}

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
    cost: leg?.cost ? minorToDecimalString(leg.cost.amount, leg.cost.currency) : '',
    costScope: leg?.cost_per_person ? 'person' : 'total',
    note: leg?.note ?? '',
  }
}

/** The PUT body; null when the cost does not parse (the form shows an error). */
export function toLegUpsert(v: LegFormValues, gap: Gap, date: string, currency: string): LegUpsert | null {
  const amount = v.cost ? parseMinor(v.cost, currency) : null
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
