/**
 * The in-app 旅书 reads the book through the member endpoints (overview, each
 * day, pages, each day's journal) and lays it out with the same ReadingView
 * as the public page. Members see everything, so nothing is withheld here.
 */
import type { DayJournal, ReaderBook, ReaderDay, ReaderItem, ReaderPhoto } from '@/api/book.types'
import type { Attachment, BookOverview, DayDetail, Item, Page } from '@/api/types'

export function photoOf(a: Attachment | null | undefined): ReaderPhoto | null {
  if (!a?.photo) return null
  return {
    url: a.urls.content,
    source_name: a.photo.source_name,
    source_url: a.photo.source_url,
    origin: a.photo.origin,
  }
}

type Photos = Map<string, Attachment>

const photoById = (photos: Photos, id: string | null) => (id ? photoOf(photos.get(id)) : null)

/** Every 配图 id the reader shows: the cover, each day's, each item's. */
export function readerPhotoIds(overview: BookOverview, days: DayDetail[]): string[] {
  const ids = [
    overview.book.cover_photo_id,
    ...overview.days.map((d) => d.photo_id),
    ...days.flatMap((d) => d.items.map((i) => i.cover_photo_id)),
  ]
  return [...new Set(ids.filter((x): x is string => Boolean(x)))]
}

function readerItem(i: Item, photos: Photos): ReaderItem {
  return {
    id: i.id,
    time: i.time,
    type: i.type,
    title: i.title,
    note: i.note,
    place: i.place,
    links: i.links,
    highlight: i.highlight,
    transport: i.transport,
    stay: i.stay ? { check_in_date: i.stay.check_in_date, check_out_date: i.stay.check_out_date } : null,
    withheld: false,
    ...(i.undecided ? { undecided: true as const } : {}),
    photo: photoById(photos, i.cover_photo_id),
  }
}

export interface AppBookParts {
  overview: BookOverview
  days: Map<string, DayDetail>
  pages: Page[]
  journals: Map<string, DayJournal>
  /** The 配图 that could be read, by id; a missing one is simply not shown. */
  photos: Photos
}

export function readerBookFromApp({ overview, days, pages, journals, photos }: AppBookParts): ReaderBook {
  const { book } = overview
  const members = overview.members.filter((m) => m.status === 'active').sort((a, b) => a.order - b.order)
  const readerDays: ReaderDay[] = overview.days.map((s) => {
    const detail = days.get(s.date)
    return {
      date: s.date,
      city: s.city,
      title: s.title,
      stay_title: s.stay_title,
      stay_withheld: false,
      photo: photoById(photos, s.photo_id),
      items: (detail?.items ?? []).map((i) => readerItem(i, photos)),
      legs: (detail?.legs ?? []).map((l) => ({
        from_item_id: l.from_item_id,
        to_item_id: l.to_item_id,
        mode: l.mode,
        ...(l.line ? { line: l.line } : {}),
        minutes: l.minutes,
        note: l.note,
      })),
      journals: (journals.get(s.date)?.entries ?? []).map((j) => ({ member_id: j.member_id, body_md: j.body_md })),
    }
  })
  return {
    title: book.title,
    start_date: book.start_date,
    end_date: book.end_date,
    timezone: book.timezone,
    local_currency: book.local_currency,
    settle_currency: book.settle_currency,
    mode: 'live',
    final_set_at: null,
    members: members.map((m) => ({ id: m.id, name: m.name, color: m.color })),
    cover_photo: photoById(photos, book.cover_photo_id),
    days: readerDays,
    pages: pages.map((p) => ({ id: p.id, title: p.title, body_md: p.body_md, pinned_date: p.pinned_date })),
    spending: null,
    tax_refunds: null,
  }
}
