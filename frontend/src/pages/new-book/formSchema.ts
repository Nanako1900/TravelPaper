import { z } from 'zod'
import type { CreateBookInput } from '@/api/books'
import { copy } from '@/copy'
import { nameField, pointCount, trimName } from '@/lib/names'
import { daysBetween } from '@/lib/time'
import { peopleMore } from '@/copy/peopleMore'

const t = copy.newBook.errors

export type CurrencyCode = keyof typeof copy.newBook.currencies
export type TimezoneName = keyof typeof copy.newBook.timezones

/** The choices offered, in the order shown. Japan first (product design §1). */
export const CURRENCIES = Object.keys(copy.newBook.currencies) as [CurrencyCode, ...CurrencyCode[]]
export const TIMEZONES = Object.keys(copy.newBook.timezones) as [TimezoneName, ...TimezoneName[]]

/** Book.title 1–80, Member.name 1–20 code points (lib/names). A book holds at most 12 people (product design §14); one is the creator. */
export const MAX_COMPANIONS = 11

const DATE = /^\d{4}-\d{2}-\d{2}$/

export const newBookSchema = z
  .object({
    title: z
      .string()
      .trim()
      .min(1, t.titleRequired)
      .refine((s) => pointCount(s) <= 80, t.titleTooLong),
    start_date: z.string().regex(DATE, t.startRequired),
    end_date: z.string().regex(DATE, t.endRequired),
    settle_currency: z.enum(CURRENCIES),
    local_currency: z.enum(CURRENCIES),
    timezone: z.enum(TIMEZONES),
    companions: z
      .array(
        z.object({
          name: nameField({ required: t.nameRequired, tooLong: t.nameTooLong, invalid: peopleMore.nameInvalid }),
        }),
      )
      .max(MAX_COMPANIONS, t.tooMany),
  })
  .superRefine((v, ctx) => {
    if (DATE.test(v.start_date) && DATE.test(v.end_date) && daysBetween(v.start_date, v.end_date) < 0) {
      ctx.addIssue({ code: 'custom', path: ['end_date'], message: t.endBeforeStart })
    }
    for (const i of duplicateIndexes(v.companions.map((c) => c.name))) {
      ctx.addIssue({ code: 'custom', path: ['companions', i, 'name'], message: t.nameDuplicate })
    }
  })

export type NewBookValues = z.infer<typeof newBookSchema>

export const defaultValues: NewBookValues = {
  title: '',
  start_date: '',
  end_date: '',
  settle_currency: 'JPY',
  local_currency: 'JPY',
  timezone: 'Asia/Tokyo',
  companions: [],
}

/** Indexes of names that repeat an earlier one (trimmed). */
export function duplicateIndexes(names: string[]): number[] {
  const seen = new Set<string>()
  const out: number[] = []
  names.forEach((raw, i) => {
    const name = trimName(raw)
    if (!name) return
    if (seen.has(name)) out.push(i)
    else seen.add(name)
  })
  return out
}

/** Parsed form values → POST /books body. */
export function toCreateBookInput(v: NewBookValues): CreateBookInput {
  return {
    title: v.title.trim(),
    start_date: v.start_date,
    end_date: v.end_date,
    timezone: v.timezone,
    local_currency: v.local_currency,
    settle_currency: v.settle_currency,
    member_names: v.companions.map((c) => trimName(c.name)),
  }
}

/** "日元 JPY", or the bare code for a currency we do not list. */
export function currencyLabel(code: string): string {
  return (copy.newBook.currencies as Record<string, string>)[code] ?? code
}
