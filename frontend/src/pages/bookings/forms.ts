import { sameFields, sameValue } from '@/lib/equal'
import { z } from 'zod'
import type { BookingPatch, MarkBookedBody } from '@/api/bookings'
import type { Booking } from '@/api/types'
import { copy } from '@/copy'
import { currencyDecimals, moneyInputText, parseMoney } from '@/lib/money'

const f = copy.bookings.form

const title = z.string().trim().min(1, f.titleRequired).max(100, f.titleTooLong)
const note = z.string().trim().max(500, f.noteTooLong)
const confirmationNo = z.string().trim().max(60, f.confirmationTooLong)

const paidFields = { amount: z.string(), currency: z.string(), confirmation_no: confirmationNo }

function checkAmount(v: { amount: string; currency: string }, ctx: z.RefinementCtx): void {
  if (v.amount.trim() && parseMoney(v.amount, v.currency) === null)
    ctx.addIssue({ code: 'custom', path: ['amount'], message: f.amountInvalid(currencyDecimals(v.currency)) })
}

export const markSchema = z
  .object({ ...paidFields, record_expense: z.boolean() })
  .superRefine(checkAmount)
  .superRefine((v, ctx) => {
    if (v.record_expense && !v.amount.trim())
      ctx.addIssue({ code: 'custom', path: ['amount'], message: copy.ledger.entry.paidRequired })
  })
export type MarkValues = z.infer<typeof markSchema>

export const addSchema = z.object({ title, due_date: z.string(), note })
export type AddValues = z.infer<typeof addSchema>

export const editSchema = z
  .object({
    title,
    assignee: z.string(),
    due_date: z.string(),
    free_cancel_until: z.string(),
    note,
    ...paidFields,
  })
  .superRefine(checkAmount)
export type EditValues = z.infer<typeof editSchema>

const orNull = (s: string): string | null => (s.trim() ? s.trim() : null)

function paidOf(v: { amount: string; currency: string }) {
  const amount = v.amount.trim() ? parseMoney(v.amount, v.currency) : null
  return amount === null ? null : { amount, currency: v.currency }
}

export function markBody(v: MarkValues): MarkBookedBody {
  const body: MarkBookedBody = {}
  const paid = paidOf(v)
  if (paid) body.paid = paid
  if (v.confirmation_no.trim()) body.confirmation_no = v.confirmation_no.trim()
  if (v.record_expense && paid) body.record_expense = true
  return body
}

export function editDefaults(b: Booking, currency: string): EditValues {
  return {
    title: b.title,
    assignee: b.assignee_member_id ?? '',
    due_date: b.due_date ?? '',
    free_cancel_until: b.free_cancel_until ?? '',
    note: b.note ?? '',
    amount: moneyInputText(b.paid),
    currency: b.paid?.currency ?? currency,
    confirmation_no: b.confirmation_no ?? '',
  }
}

/** Nobody changed what the sheet shows: the booking only got a file, say. */
export const sameContent = (a: Booking, b: Booking): boolean =>
  sameFields(a, b, [
    'title',
    'status',
    'assignee_member_id',
    'due_date',
    'free_cancel_until',
    'note',
    'paid',
    'confirmation_no',
  ])

/** Only the fields that changed (JSON Merge Patch), so "还是用我的" re-applies just those. */
export function editPatch(b: Booking, v: EditValues): BookingPatch {
  const next: BookingPatch = {
    title: v.title.trim(),
    assignee_member_id: v.assignee || null,
    due_date: v.due_date || null,
    free_cancel_until: v.free_cancel_until || null,
    note: orNull(v.note),
  }
  if (b.status === 'booked') {
    next.paid = paidOf(v)
    next.confirmation_no = orNull(v.confirmation_no)
  }
  const patch: BookingPatch = {}
  for (const [key, value] of Object.entries(next) as [keyof BookingPatch, unknown][]) {
    if (!sameValue(value, b[key] ?? null)) Object.assign(patch, { [key]: value })
  }
  return patch
}
