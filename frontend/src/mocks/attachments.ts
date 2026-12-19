/**
 * Attachment rules for the mock backend (product design §8.5, architecture.md §7):
 * who may see what, what a file may be, what the server computes.
 */
import type { Attachment, Book, Expense, Id } from '@/api/types'
import { db } from './db'
import { canSee as canSeeExpense } from './ledger'

/** Image and PDF only, 20 MB each (product design §14). SVG is refused: it can carry script. */
export const ALLOWED_MIME = new Set([
  'image/jpeg',
  'image/png',
  'image/webp',
  'image/gif',
  'image/heic',
  'image/heif',
  'application/pdf',
])
export const MAX_BYTES = 20 * 1024 * 1024

/** The expense a receipt hangs on, also when that expense is in the trash (its privacy goes with it). */
function expenseOf(a: Attachment): Expense | undefined {
  const t = a.target
  if (t?.type !== 'expense') return undefined
  const live = db.expenses.find((e) => e.id === t.id && e.book_id === a.book_id)
  if (live) return live
  const trashed = db.trash.find((x) => x.entity === 'expenses' && x.value.id === t.id && x.value.book_id === a.book_id)
  return trashed?.value as Expense | undefined
}

/**
 * Who sees an attachment: an unfiled one only its uploader; a receipt on a
 * personal expense only that expense's owner; everything else every member.
 */
export function canSeeAttachment(a: Attachment, viewer: Id): boolean {
  if (a.role === 'inbox') return a.uploaded_by_member_id === viewer
  const expense = expenseOf(a)
  if (expense) return canSeeExpense(expense, viewer)
  return true
}

/** `visibility` is computed from where it hangs now. */
export function viewAttachment(a: Attachment): Attachment {
  const personal = expenseOf(a)?.split.mode === 'personal'
  return { ...a, visibility: a.role === 'inbox' || personal ? 'private' : 'book' }
}

export function findVisible(book: Book, id: unknown): Attachment | undefined {
  const a = db.attachments.find((x) => x.id === id && x.book_id === book.id)
  return a && canSeeAttachment(a, book.me) ? a : undefined
}

export type FilingType = 'expense' | 'booking' | 'item'

/** Does the filing target exist in this book, and may the viewer see it? */
export function targetExists(book: Book, type: FilingType, id: string): boolean {
  if (type === 'expense') {
    const e = db.expenses.find((x) => x.id === id && x.book_id === book.id)
    return Boolean(e && canSeeExpense(e, book.me))
  }
  if (type === 'booking') return db.bookings.some((x) => x.id === id && x.book_id === book.id)
  return db.items.some((x) => x.id === id && x.book_id === book.id)
}

/** A receipt on an expense, a voucher on anything else. */
export const roleFor = (type: FilingType): Attachment['role'] => (type === 'expense' ? 'receipt' : 'voucher')

/** Someone else's private attachment, in the change feed or the trash. */
export function hiddenAttachment(value: unknown, viewer: Id | undefined): boolean {
  const a = value as Attachment | null
  return Boolean(a && viewer && 'role' in a && 'mime' in a && !canSeeAttachment(a, viewer))
}

export function inboxOf(book: Book): Attachment[] {
  return db.attachments
    .filter((a) => a.book_id === book.id && a.role === 'inbox' && a.uploaded_by_member_id === book.me)
    .sort((a, b) => b.created_at.localeCompare(a.created_at))
    .map(viewAttachment)
}
