/**
 * Milestone 5 shapes: 旅书阅读, 页面, 手记, 只读链接, 导出 — taken from the
 * generated openapi types (schema.gen.ts, openapi 0.6.0). Entities `Page` and
 * `Journal` stay in types.ts.
 */
import type { components } from './schema.gen'
import type { Id, Journal, Page, PhotoOrigin } from './types'

type S = components['schemas']

/** GET /books/{id}/pages — every page of the book, in `sort` order; one page, `next_cursor` always null. */
export type PageList = { items: Page[]; next_cursor: null }

/**
 * POST /books/{id}/pages. `kind` defaults to `page`, `sort` to the end; the
 * web form leaves both out.
 */
export type NewPageInput = Pick<S['NewPageInput'], 'title' | 'body_md' | 'pinned_date'>

/** PATCH /books/{id}/pages/{page_id} (JSON Merge Patch). */
export type PagePatch = Partial<NewPageInput>

/** POST /books/{id}/pages/{page_id}/move: after that page, or first with null. */
export type MovePageInput = S['MovePageInput']

/** GET and PUT /books/{id}/journal/{date}: everyone's entry for that day, in member join order. */
export interface DayJournal {
  date: S['DayJournal']['date']
  entries: Journal[]
}

/** PUT /books/{id}/journal/{date}. null or "" removes my entry. */
export type WriteJournalInput = S['WriteJournalInput']

/** What the read-only link may show besides 封面、总览、每一天、自由页面. `journals` is always false. */
export type ShareInclude = S['ShareInclude']

/** The options a person can switch: 手记 never goes out (openapi ShareInclude.journals is constant false). */
export type ShareIncludeKey = Exclude<keyof ShareInclude, 'journals'>

export type ShareMode = S['ShareSettings']['mode']

/**
 * GET and PUT /books/{id}/share. `version` is 0 until the first save (sent
 * as If-Match "0"). `expires_on` is the last day in the book's timezone;
 * `expires_at` the instant it stops (null with `expires_on` only for a year
 * outside four digits).
 */
export type ShareSettings = S['ShareSettings']

/**
 * PUT /books/{id}/share body. Keys left out stay; `include` merges key by
 * key; at most one of `expires_on` / `expires_at`; `rotate` only while on.
 */
export interface SharePatch {
  enabled?: boolean
  mode?: ShareMode
  expires_on?: S['DateString'] | null
  include?: Partial<Record<ShareIncludeKey, boolean>>
  rotate?: true
}

// --- PublicBook: GET /public/books/{token} ----------------------------------

export type PublicBook = S['PublicBook']
export type PublicDay = S['PublicDay']
export type PublicItem = S['PublicItem']
export type PublicLeg = S['PublicLeg']
export type PublicPage = S['PublicPage']
export type PublicPhoto = S['PublicPhoto']
export type PublicMember = S['PublicMember']
export type PublicSpending = S['PublicSpending']
export type PublicTaxRefunds = S['PublicTaxRefunds']

// --- The reading view --------------------------------------------------------
// The public page never gets journals (PublicDay.journals is always []); the
// in-app 旅书 shows members theirs. The reading view takes this wider shape,
// which every PublicBook already is.

export interface ReaderJournal {
  member_id: Id
  body_md: string
}

/**
 * A 配图 in the reading view. The public page only ever gets pictures of our
 * own (`origin: 'own'`); members reading in the app also see pictures from
 * elsewhere and AI pictures, with their source.
 */
export type ReaderPhoto = Omit<PublicPhoto, 'origin'> & { origin: PhotoOrigin }
export type ReaderItem = Omit<PublicItem, 'photo'> & { photo: ReaderPhoto | null }
export type ReaderDay = Omit<PublicDay, 'journals' | 'photo' | 'items'> & {
  journals: ReaderJournal[]
  photo: ReaderPhoto | null
  items: ReaderItem[]
}
export type ReaderBook = Omit<PublicBook, 'days' | 'cover_photo'> & {
  days: ReaderDay[]
  cover_photo: ReaderPhoto | null
}

export type ExportFormat = 'markdown' | 'archive'

/** openapi `body_md` maxLength for pages and journals, in characters (code points), as the backend counts. */
export const MARKDOWN_MAX = 65536
