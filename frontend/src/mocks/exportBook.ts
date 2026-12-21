/**
 * GET /books/{id}/export for the mock: a Markdown file to read, or a zip with
 * the whole book as data (book.json) plus attachments/ (api.md 里程碑 5).
 * Both contain only what the viewer may see: someone else's personal expense
 * and its receipts never go in, nor anyone else's inbox. A 配图 from elsewhere
 * or made by an AI never goes in either, nor any reference to it (openapi
 * 0.10.0 BookArchive).
 */
import type { Attachment, Book, Item } from '@/api/types'
import { dateRange, formatDayLabel, formatItemTime } from '@/lib/time'
import { bookMembers, daySummary, db } from './db'
import { canSeeAttachment, viewAttachment } from './attachments'
import { bookExpenses, canSee } from './ledger'

const byDate = (bookId: string, date: string) =>
  db.items.filter((i) => i.book_id === bookId && i.date === date).sort((a, b) => a.sort.localeCompare(b.sort))

function itemLine(i: Item): string {
  const t = formatItemTime(i.time)
  const time = t.secondary ? `${t.primary}–${t.secondary}` : t.primary
  const parts = [time, i.title, i.place?.name].filter(Boolean).join(' · ')
  return i.note ? `- ${parts}\n  ${i.note}` : `- ${parts}`
}

/** Markdown for people. Headings are the book's own words plus dates; the layout is the export format. */
export function bookMarkdown(book: Book): string {
  const members = bookMembers(book.id).filter((m) => m.status === 'active')
  const name = new Map(members.map((m) => [m.id, m.name]))
  const out: string[] = [`# ${book.title}`, '', `${book.start_date} – ${book.end_date}`, '']
  out.push(members.map((m) => m.name).join('、'), '')
  for (const date of dateRange(book.start_date, book.end_date)) {
    const d = daySummary(book.id, date)
    out.push(`## ${[formatDayLabel(date), d.city, d.title].filter(Boolean).join(' · ')}`, '')
    out.push(...byDate(book.id, date).map(itemLine), '')
    for (const p of db.pages.filter((x) => x.book_id === book.id && x.pinned_date === date)) {
      out.push(`### ${p.title}`, '', p.body_md, '')
    }
    for (const j of db.journals.filter((x) => x.book_id === book.id && x.date === date)) {
      out.push(`### ${name.get(j.member_id) ?? ''}`, '', j.body_md, '')
    }
  }
  const pages = db.pages
    .filter((p) => p.book_id === book.id && !p.pinned_date)
    .sort((a, b) => a.sort.localeCompare(b.sort))
  for (const p of pages) out.push(`## ${p.title}`, '', p.body_md, '')
  return `${out.join('\n').trimEnd()}\n`
}

const notOurs = (a: Attachment) => a.role === 'photo' && a.photo !== null && a.photo.origin !== 'own'

/** The attachments the viewer may see (my own 待整理 included, nobody else's), without others' pictures. */
export function exportedAttachments(book: Book): Attachment[] {
  return db.attachments
    .filter((a) => a.book_id === book.id && canSeeAttachment(a, book.me) && !notOurs(a))
    .map(viewAttachment)
}

/** Drops every pointer to a picture that is not exported. */
function scrubPhotos<T extends object>(value: T, left: Set<string>): T {
  const v = value as Record<string, unknown>
  const out: Record<string, unknown> = { ...v }
  for (const k of ['cover_photo_id', 'photo_id'] as const) {
    if (typeof v[k] === 'string' && left.has(v[k])) out[k] = null
  }
  if (Array.isArray(v.photo_ids)) out.photo_ids = v.photo_ids.filter((id) => !left.has(id as string))
  if (Array.isArray(v.candidates)) out.candidates = v.candidates.map((c: object) => scrubPhotos(c, left))
  return out as T
}

/** Where an attachment's file sits in the zip: `attachments/<id>-<its name, without slashes>`. */
export const archivePath = (a: Attachment) => `attachments/${a.id}-${a.filename.replace(/[/\\]/g, '_')}`

/** book.json plus each attachment's bytes. */
export function bookArchive(book: Book): Uint8Array {
  const files = exportedAttachments(book).flatMap((a) => {
    const stored = db.files.get(a.id)
    return stored ? [{ name: archivePath(a), bytes: stored.bytes }] : []
  })
  return zip([{ name: 'book.json', text: bookArchiveJson(book) }, ...files])
}

/** Everything the viewer can see, as data. */
export function bookArchiveJson(book: Book): string {
  const of = <T extends { book_id: string }>(list: T[]) => list.filter((x) => x.book_id === book.id)
  const left = new Set(db.attachments.filter((a) => a.book_id === book.id && notOurs(a)).map((a) => a.id))
  const data = {
    export_version: 1,
    exported_at: new Date().toISOString(),
    book: scrubPhotos(book, left),
    members: bookMembers(book.id),
    days: dateRange(book.start_date, book.end_date).map((d) => scrubPhotos(daySummary(book.id, d), left)),
    items: of(db.items).map((i) => scrubPhotos(i, left)),
    legs: of(db.legs),
    bookings: of(db.bookings),
    expenses: bookExpenses(book.id).filter((e) => canSee(e, book.me)),
    rates: of(db.rates),
    transfers: of(db.transfers),
    pages: of(db.pages),
    journals: of(db.journals),
    attachments: exportedAttachments(book),
  }
  return JSON.stringify(data, null, 2)
}

// --- a tiny "stored" (uncompressed) zip writer ----------------------------------

const CRC_TABLE = Array.from({ length: 256 }, (_, n) => {
  let c = n
  for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1
  return c >>> 0
})

function crc32(bytes: Uint8Array): number {
  let c = 0xffffffff
  for (const b of bytes) c = (CRC_TABLE[(c ^ b) & 0xff] ?? 0) ^ (c >>> 8)
  return (c ^ 0xffffffff) >>> 0
}

function header(size: number, fill: (v: DataView) => void): Uint8Array {
  const buf = new Uint8Array(size)
  fill(new DataView(buf.buffer))
  return buf
}

/** A zip with each file stored as-is. Enough for the mock; the real server streams one. */
export function zip(files: ({ name: string; text: string } | { name: string; bytes: Uint8Array })[]): Uint8Array {
  const enc = new TextEncoder()
  const parts: Uint8Array[] = []
  const central: Uint8Array[] = []
  let offset = 0
  for (const f of files) {
    const name = enc.encode(f.name)
    const data = 'bytes' in f ? f.bytes : enc.encode(f.text)
    const crc = crc32(data)
    const local = header(30, (v) => {
      v.setUint32(0, 0x04034b50, true)
      v.setUint16(4, 20, true)
      v.setUint16(6, 0x0800, true) // UTF-8 names
      v.setUint32(14, crc, true)
      v.setUint32(18, data.length, true)
      v.setUint32(22, data.length, true)
      v.setUint16(26, name.length, true)
    })
    central.push(
      header(46, (v) => {
        v.setUint32(0, 0x02014b50, true)
        v.setUint16(4, 20, true)
        v.setUint16(6, 20, true)
        v.setUint16(8, 0x0800, true)
        v.setUint32(16, crc, true)
        v.setUint32(20, data.length, true)
        v.setUint32(24, data.length, true)
        v.setUint16(28, name.length, true)
        v.setUint32(42, offset, true)
      }),
      name,
    )
    parts.push(local, name, data)
    offset += local.length + name.length + data.length
  }
  const centralSize = central.reduce((n, p) => n + p.length, 0)
  const end = header(22, (v) => {
    v.setUint32(0, 0x06054b50, true)
    v.setUint16(8, files.length, true)
    v.setUint16(10, files.length, true)
    v.setUint32(12, centralSize, true)
    v.setUint32(16, offset, true)
  })
  const all = [...parts, ...central, end]
  const out = new Uint8Array(all.reduce((n, p) => n + p.length, 0))
  let at = 0
  for (const p of all) {
    out.set(p, at)
    at += p.length
  }
  return out
}
