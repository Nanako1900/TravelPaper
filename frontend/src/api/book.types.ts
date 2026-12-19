/**
 * Milestone 5 shapes: 旅书阅读, 页面, 手记, 只读链接, 导出.
 * Source: docs/contract/data-model.md (组合结构: DayJournal, ShareSettings,
 * PublicBook and its parts) and docs/contract/api.md (里程碑 5).
 * Entities `Page` and `Journal` stay in types.ts.
 */
import type {
  Currency,
  DateString,
  Id,
  ItemTime,
  ItemType,
  Journal,
  LegMode,
  Link,
  Money,
  Page,
  TimeString,
  Timestamp,
} from './types'

/** GET /books/{id}/pages — every page of the book, in `sort` order. */
export type PageList = { items: Page[]; next_cursor: string | null }

/** POST /books/{id}/pages */
export interface NewPageInput {
  title: string
  body_md: string
  pinned_date: DateString | null
}

/** PATCH /books/{id}/pages/{page_id} (JSON Merge Patch) */
export type PagePatch = Partial<NewPageInput>

/** GET and PUT /books/{id}/journal/{date}: everyone's entry for that day. */
export interface DayJournal {
  date: DateString
  /** One per member who wrote something, in member join order. */
  entries: Journal[]
}

/** What the read-only link may show besides 封面、总览、每一天、自由页面 (always in). */
export interface ShareInclude {
  /** 住处的名字、地址和备注. */
  stay_names: boolean
  /** Pictures whose `photo.origin` is `external`. */
  external_photos: boolean
  /** 手记. */
  journals: boolean
  /** Spending totals only: total, per person, by category. Never a single expense. */
  ledger: boolean
  /** Tax-refund totals only. */
  tax_refunds: boolean
}

export type ShareMode = 'live' | 'final'

/** GET and PUT /books/{id}/share */
export interface ShareSettings {
  enabled: boolean
  /** null while off. A new one each time the link is turned on or rotated. */
  token: string | null
  /** The full public address; null while off. */
  url: string | null
  /** The last day (book timezone) the link works; null = no end. */
  expires_on: DateString | null
  mode: ShareMode
  include: ShareInclude
  /** 0 until someone first saves the settings. PUT sends it as If-Match. */
  version: number
  updated_at: Timestamp | null
  updated_by_member_id: Id | null
}

/** PUT /books/{id}/share body. Fields left out stay as they are; `include` merges key by key. */
export interface SharePatch {
  enabled?: boolean
  expires_on?: DateString | null
  mode?: ShareMode
  include?: Partial<ShareInclude>
  /** true: issue a new token; the old link stops working at once. */
  rotate?: boolean
}

// --- PublicBook: GET /public/books/{token} ----------------------------------
// Every field is listed. Anything not listed here never leaves the server.

export interface PublicPhoto {
  /** Served under the same token: /api/v1/public/books/{token}/photos/{photo_id}. */
  url: string
  source_name: string
  source_url: string | null
  origin: 'external' | 'own' | 'ai_generated'
}

export interface PublicMember {
  id: Id
  name: string
  color: number
}

export interface PublicTransport {
  from: string
  to: string
  service: string
  number: string | null
  depart_time: TimeString | null
  arrive_time: TimeString | null
}

export interface PublicItem {
  id: Id
  time: ItemTime
  type: ItemType
  /** null when the item is a stay and stay names are not shared. */
  title: string | null
  note: string | null
  place: { name: string; address: string | null; maps_url: string | null } | null
  links: Link[]
  highlight: boolean
  transport: PublicTransport | null
  stay: { check_in_date: DateString; check_out_date: DateString } | null
  /** true: title, note, place and links were withheld (a stay, stay names not shared). */
  withheld: boolean
  photo: PublicPhoto | null
}

export interface PublicLeg {
  /** null = that night's stay */
  from_item_id: Id | null
  to_item_id: Id | null
  mode: LegMode
  minutes: number | null
  note: string | null
}

export interface PublicJournal {
  member_id: Id
  body_md: string
}

export interface PublicDay {
  date: DateString
  city: string | null
  title: string | null
  /** null when stay names are not shared. */
  stay_title: string | null
  /** true: there is a stay that night but its name is not shared. */
  stay_withheld: boolean
  photo: PublicPhoto | null
  items: PublicItem[]
  legs: PublicLeg[]
  /** Empty unless journals are shared. */
  journals: PublicJournal[]
}

export interface PublicPage {
  id: Id
  title: string
  body_md: string
  /** Shown inside that day; null = among the free pages. */
  pinned_date: DateString | null
}

export interface PublicSpending {
  /** Settle currency; shared expenses only, personal ones never count. */
  total: Money
  per_person: Money
  by_category: { category: ItemType; actual: Money }[]
}

export interface PublicTaxRefunds {
  pending_customs: Money
  customs_confirmed: Money
  refunded: Money
}

export interface PublicBook {
  title: string
  start_date: DateString
  end_date: DateString
  timezone: string
  local_currency: Currency
  settle_currency: Currency
  mode: ShareMode
  /** When mode is `final`: when that 定稿 was set. */
  final_set_at: Timestamp | null
  members: PublicMember[]
  cover_photo: PublicPhoto | null
  days: PublicDay[]
  /** Only `kind: page`; pasted originals never go out. In `sort` order. */
  pages: PublicPage[]
  /** null unless `include.ledger`. */
  spending: PublicSpending | null
  /** null unless `include.tax_refunds`. */
  tax_refunds: PublicTaxRefunds | null
}

export type ExportFormat = 'markdown' | 'archive'
