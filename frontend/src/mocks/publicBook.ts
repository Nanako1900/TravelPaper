/**
 * The read-only link's payload (data-model.md PublicBook), built field by
 * field from a whitelist. Nothing is copied with a spread: a new field on an
 * entity never reaches the public page until it is listed here.
 *
 * Never out: expenses, balances, transfers, rates, bookings (assignees,
 * confirmation numbers, paid amounts), stay confirmation / room / guests,
 * ticket reservation numbers / seats / pickup / fares, estimates, attachments
 * and their ids, the inbox, change sets, snapshots, versions, who edited,
 * avatars and accounts, the invite and share tokens, pasted originals.
 */
import type {
  PublicBook,
  PublicDay,
  PublicItem,
  PublicLeg,
  PublicPage,
  PublicPhoto,
  PublicSpending,
  PublicTaxRefunds,
} from '@/api/book.types'
import type { Book, Expense, Id, Item, Leg, Money } from '@/api/types'
import { now as clockNow } from '@/lib/clock'
import { dateRange } from '@/lib/time'
import { bookMembers, db, daySummary, viewBook } from './db'
import type { StoredShare } from './fixtures/sampleBook'
import { bookExpenses, budget } from './ledger'

/** A link past its `expires_at` is off for visitors, and turning it on again issues a new one. */
export function shareExpired(s: Pick<StoredShare, 'expires_at'>, at: Date = clockNow()): boolean {
  return s.expires_at !== null && Date.parse(s.expires_at) <= at.getTime()
}

/** The share whose token this is, if the link works today; otherwise null (one answer for every failure). */
export function shareByToken(token: string): { book: Book; share: StoredShare } | null {
  for (const [bookId, share] of db.shares) {
    if (!share.enabled || !share.token || share.token !== token) continue
    const book = db.books.find((b) => b.id === bookId)
    if (!book) return null
    if (shareExpired(share)) return null
    return { book, share }
  }
  return null
}

const isStay = (i: Item) => i.type === 'stay'

/**
 * A 配图 as the read-only link shows it, or null. Only attachments whose role
 * is `photo` ever come out (never a receipt, voucher or anything in 待整理),
 * and only our own pictures: one from elsewhere or made by an AI never does
 * (openapi 0.10.0). Its file is served under the same token.
 */
function publicPhoto(book: Book, share: StoredShare, id: Id | null): PublicPhoto | null {
  if (!id || !share.token) return null
  const a = db.attachments.find((x) => x.id === id && x.book_id === book.id && x.role === 'photo')
  if (!a?.photo) return null
  if (a.photo.origin !== 'own') return null
  return {
    url: `/api/v1/public/books/${encodeURIComponent(share.token)}/photos/${a.id}`,
    source_name: a.photo.source_name,
    source_url: a.photo.source_url,
    origin: 'own',
  }
}

function publicItem(i: Item, showStay: boolean, photo: (id: Id | null) => PublicPhoto | null): PublicItem {
  const withheld = isStay(i) && !showStay
  return {
    id: i.id,
    time: i.time,
    type: i.type,
    title: withheld ? null : i.title,
    note: withheld ? null : i.note,
    place: withheld || !i.place ? null : { name: i.place.name, address: i.place.address, maps_url: i.place.maps_url },
    links: withheld ? [] : i.links.map((l) => ({ label: l.label, url: l.url })),
    highlight: i.highlight,
    transport: i.transport
      ? {
          from: i.transport.from,
          to: i.transport.to,
          service: i.transport.service,
          number: i.transport.number,
          depart_time: i.transport.depart_time,
          arrive_time: i.transport.arrive_time,
        }
      : null,
    stay: i.stay ? { check_in_date: i.stay.check_in_date, check_out_date: i.stay.check_out_date } : null,
    withheld,
    // Undecided: only the placeholder and the flag; never the options or the deadline.
    ...(i.undecided ? { undecided: true as const } : {}),
    // A withheld stay shows no picture either: it could give the place away.
    photo: withheld ? null : photo(i.cover_photo_id),
  }
}

function publicLeg(l: Leg): PublicLeg {
  return {
    from_item_id: l.from_item_id,
    to_item_id: l.to_item_id,
    mode: l.mode,
    ...(l.line ? { line: l.line } : {}),
    minutes: l.minutes,
    note: l.note,
  }
}

function publicDay(book: Book, date: string, share: StoredShare): PublicDay {
  const s = daySummary(book.id, date)
  const items = db.items
    .filter((i) => i.book_id === book.id && i.date === date)
    .sort((a, b) => a.sort.localeCompare(b.sort))
  return {
    date,
    city: s.city,
    title: s.title,
    stay_title: share.include.stay_names ? s.stay_title : null,
    stay_withheld: !share.include.stay_names && s.stay_item_id !== null,
    photo: publicPhoto(book, share, s.photo_id),
    items: items.map((i) => publicItem(i, share.include.stay_names, (id) => publicPhoto(book, share, id))),
    legs: db.legs.filter((l) => l.book_id === book.id && l.date === date).map(publicLeg),
    // 手记 never go out (openapi PublicDay.journals is always empty).
    journals: [],
  }
}

function publicPages(bookId: string): PublicPage[] {
  return db.pages
    .filter((p) => p.book_id === bookId && p.kind === 'page')
    .sort((a, b) => a.sort.localeCompare(b.sort))
    .map((p) => ({ id: p.id, title: p.title, body_md: p.body_md, pinned_date: p.pinned_date }))
}

/** Totals only, from the same numbers as 预算和实际 (shared expenses; personal ones never count). */
function spending(book: Book): PublicSpending {
  const b = budget(book)
  const people = Math.max(1, bookMembers(book.id).filter((m) => m.status === 'active').length)
  const cur = book.settle_currency
  return {
    total: { amount: b.total.actual.amount, currency: cur },
    per_person: { amount: Math.floor(b.total.actual.amount / people), currency: cur },
    by_category: b.by_category
      .filter((c) => c.actual.amount > 0)
      .map((c) => ({ category: c.category, actual: { amount: c.actual.amount, currency: cur } })),
  }
}

function taxRefunds(book: Book): PublicTaxRefunds {
  const cur = book.local_currency
  const shared = bookExpenses(book.id).filter((e) => e.tax_refund && e.split.mode !== 'personal')
  const sum = (status: string, pick: (e: Expense) => Money | null | undefined): Money => ({
    amount: shared
      .filter((e) => e.tax_refund?.status === status)
      .reduce((n, e) => {
        const m = pick(e)
        return m && m.currency === cur ? n + m.amount : n
      }, 0),
    currency: cur,
  })
  return {
    pending_customs: sum('pending_customs', (e) => e.tax_refund?.estimated_refund),
    customs_confirmed: sum('customs_confirmed', (e) => e.tax_refund?.estimated_refund),
    refunded: sum('refunded', (e) => e.tax_refund?.refunded),
  }
}

/**
 * ASSUMPTION (mock only): the mock keeps no snapshot contents, so `final`
 * mode serves today's content and only reports when the 定稿 was set.
 */
export function buildPublicBook(book: Book, share: StoredShare): PublicBook {
  const final = db.snapshots.find((s) => s.book_id === book.id && s.is_current_final)
  return {
    title: book.title,
    start_date: book.start_date,
    end_date: book.end_date,
    timezone: book.timezone,
    local_currency: book.local_currency,
    settle_currency: book.settle_currency,
    mode: share.mode,
    final_set_at: share.mode === 'final' ? (final?.created_at ?? null) : null,
    members: bookMembers(book.id)
      .filter((m) => m.status === 'active')
      .sort((a, b) => a.order - b.order)
      .map((m) => ({ id: m.id, name: m.name, color: m.color })),
    cover_photo: publicPhoto(book, share, viewBook(book).cover_photo_id),
    days: dateRange(book.start_date, book.end_date).map((d) => publicDay(book, d, share)),
    pages: publicPages(book.id),
    spending: share.include.ledger ? spending(book) : null,
    tax_refunds: share.include.tax_refunds ? taxRefunds(book) : null,
  }
}

/** The ids of every picture this payload shows: the only ones `/public/books/{token}/photos/{id}` serves. */
export function publicPhotoIds(payload: PublicBook): Set<string> {
  const urls = [
    payload.cover_photo?.url,
    ...payload.days.flatMap((d) => [d.photo?.url, ...d.items.map((i) => i.photo?.url)]),
  ]
  return new Set(urls.filter((u): u is string => Boolean(u)).map((u) => u.slice(u.lastIndexOf('/') + 1)))
}
