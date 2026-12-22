/**
 * ============================================================================
 *  HAND-WRITTEN ENTITY TYPES
 * ============================================================================
 *  Hand-written views of openapi.yaml's schemas (data-model.md, api.md),
 *  kept because they carry the page's own notes. New types should alias
 *  `components['schemas'][...]` from schema.gen.ts instead. types.contract.ts
 *  checks every type here against the generated one, so `tsc -b` fails when
 *  openapi changes and this file has not followed.
 *
 *  Section A mirrors the entities of data-model.md one-to-one.
 *  Section B mirrors its 组合结构 (the composite shapes some endpoints return).
 * ============================================================================
 */
import type { components } from './schema.gen'

// ---------------------------------------------------------------------------
// A. Entities (data-model.md)
// ---------------------------------------------------------------------------

/** UUID v7. */
export type Id = string
/** `YYYY-MM-DD`, in the book's timezone. */
export type DateString = string
/** `HH:MM`, 24h, in the book's timezone. */
export type TimeString = string
/** RFC 3339, UTC. */
export type Timestamp = string
/** ISO 4217 code, e.g. `JPY`. */
export type Currency = string
/** Decimal as a string, e.g. `"0.10"`. Never parse into a float for money math. */
export type Decimal = string

/** Common fields on every editable entity. */
export interface Versioned {
  id: Id
  book_id: Id
  version: number
  created_at: Timestamp
  updated_at: Timestamp
  /** Who changed it last; a conflict names this person. */
  updated_by_member_id: Id
}

/** Integer amount in the currency's minor unit. */
export interface Money {
  amount: number
  currency: Currency
}

/** `min === max` means an exact figure. */
export interface MoneyRange {
  min: number
  max: number
  currency: Currency
}

export interface User {
  id: Id
  display_name: string
  avatar_url: string | null
}

export type BookPhase = 'before' | 'during' | 'after'

/** One of the (at most 3) latest change sets since the 定稿. */
export interface BaselineHighlight {
  change_set_id: Id
  actor: Actor
  summary: string | null
  op_count: number
}

export interface Baseline {
  snapshot_id: Id
  set_at: Timestamp
  set_by_member_id: Id | null
  changes_since: number
  ai_changes_since: number
  highlights: BaselineHighlight[]
}

export interface Book extends Versioned {
  title: string
  start_date: DateString
  end_date: DateString
  timezone: string
  local_currency: Currency
  settle_currency: Currency
  cover_photo_id: Id | null
  archived: boolean
  /** computed */
  phase: BookPhase
  /** computed */
  baseline: Baseline | null
  /** computed: the viewer's member_id in this book */
  me: Id
  /** Someone asked to delete the book and waits for a second person (api.md). */
  pending_deletion?: PendingApproval | null
  /** Deleted, still restorable for 7 days. Only on 我的旅书 (GET /books). */
  deleted_at?: Timestamp | null
  /** computed: every cover picture, oldest first; left out when there is none (openapi PhotoIDs). */
  photo_ids?: Id[]
}

/** A two-person request (delete a book, remove a member) waiting for someone else's yes. */
export interface PendingApproval {
  requested_by_member_id: Id
  requested_at: Timestamp
}

export type MemberStatus = 'active' | 'left' | 'removed'

export interface Member extends Versioned {
  name: string
  claimed: boolean
  status: MemberStatus
  color: number
  avatar_url: string | null
  order: number
  /** Someone asked to remove this member and waits for a third person (api.md). */
  pending_removal?: PendingApproval | null
}

export interface Day {
  date: DateString
  /** 0 for a day nobody has edited yet. Sent as If-Match when editing it. */
  version: number
  /**
   * Who edited the day last; null while `version` is 0. data-model.md gives
   * every editable entity this field but leaves it out of the Day table.
   */
  updated_by_member_id: Id | null
  city: string | null
  title: string | null
  /** computed */
  stay_item_id: Id | null
  /** computed */
  drift: number
  /** The main 配图: the chosen one, else the earliest (openapi Day). */
  photo_id: Id | null
  /** computed: every 配图 of the day, oldest first; left out when there is none (openapi PhotoIDs). */
  photo_ids?: Id[]
}

export type ItemTime =
  | { kind: 'exact'; start: TimeString }
  | { kind: 'range'; start: TimeString; end: TimeString }
  | { kind: 'period'; label: string }
  | { kind: 'none' }

export type ItemType = 'transport' | 'stay' | 'food' | 'sight' | 'shop' | 'other'

export interface Link {
  label: string
  url: string
}

export interface Place {
  name: string
  address: string | null
  maps_url: string | null
}

export interface Transport {
  from: string
  to: string
  service: string
  number: string | null
  depart_time: TimeString | null
  arrive_time: TimeString | null
  seat_class: string | null
  pax: number
  fare: Money | null
  booking_rule: string | null
  reservation_no: string | null
  seats: string | null
  pickup: string | null
}

export interface Stay {
  check_in_date: DateString
  check_out_date: DateString
  check_in_time: TimeString | null
  check_out_time: TimeString | null
  room: string | null
  guests: number | null
  confirmation_no: string | null
}

export interface Item extends Versioned {
  date: DateString
  /** Opaque ordering key. Never parse it; use the move endpoint. */
  sort: string
  time: ItemTime
  title: string
  type: ItemType
  note: string | null
  links: Link[]
  place: Place | null
  estimate: MoneyRange | null
  estimate_per_person: boolean
  /** Empty array means everyone. */
  participant_ids: Id[]
  needs_booking: boolean
  highlight: boolean
  transport: Transport | null
  stay: Stay | null
  cover_photo_id: Id | null
  /** computed */
  booking_id: Id | null
  /** computed */
  attachment_ids: Id[]
  /** computed: every 配图, oldest first; left out when there is none (openapi PhotoIDs). */
  photo_ids?: Id[]
  /**
   * 2–6 places still being weighed (a stay, a meal…), in their order; only
   * on an item that has them. Once one is chosen the list stays, and the
   * item carries the chosen one's name, place, estimate, links, note and 配图.
   */
  candidates?: Candidate[]
  /** computed: true while none is chosen (present with `candidates`). */
  undecided?: boolean
  /** computed: the chosen candidate; null while undecided. */
  chosen_candidate_id?: Id | null
  /** The last day to decide by; null when none is set. */
  decide_by?: DateString | null
}

/** One option of an undecided item (openapi Candidate). No version of its own: writes use the item's. */
export interface Candidate {
  id: Id
  name: string
  place: Place | null
  estimate: MoneyRange | null
  estimate_per_person: boolean
  links: Link[]
  note: string | null
  stay: Stay | null
  transport: Transport | null
  /** computed: its 配图, oldest first. */
  photo_ids: Id[]
}

/** Old `subway`, `jr`, `shinkansen` come back as `metro`, `train`, `high_speed_rail`. */
export type LegMode =
  | 'walk'
  | 'metro'
  | 'train'
  | 'high_speed_rail'
  | 'bus'
  | 'tram'
  | 'taxi'
  | 'car'
  | 'ferry'
  | 'flight'
  | 'bike'
  | 'other'

export interface Leg extends Versioned {
  date: DateString
  /** null = that night's stay */
  from_item_id: Id | null
  /** null = that night's stay */
  to_item_id: Id | null
  mode: LegMode
  /** The line, flight or train name; left out or null when there is none. */
  line?: string | null
  minutes: number | null
  cost: Money | null
  cost_per_person: boolean
  note: string | null
  maps_url: string | null
}

export type BookingStatus = 'todo' | 'booked' | 'dropped'

export interface Booking extends Versioned {
  title: string
  item_id: Id | null
  /** null = nobody has claimed it */
  assignee_member_id: Id | null
  due_date: DateString | null
  status: BookingStatus
  paid: Money | null
  free_cancel_until: DateString | null
  confirmation_no: string | null
  note: string | null
  expense_id: Id | null
  /** computed: the vouchers, oldest first; left out when there is none (openapi Booking). */
  attachment_ids?: Id[]
}

export interface Payer {
  member_id: Id
  amount: number
}

export type SplitMode = 'equal' | 'subset' | 'shares' | 'exact' | 'personal'

export interface SplitPart {
  member_id: Id
  shares?: number
  amount?: number
}

export interface Split {
  mode: SplitMode
  parts: SplitPart[]
}

export type TaxRefundStatus = 'pending_customs' | 'customs_confirmed' | 'refunded' | 'failed'

/**
 * A tax-refund hint as a code plus data (data-model.md 退税 `hints`); the
 * page words it. Amounts in `below_threshold` are tax-excluded.
 */
export type TaxRefundHint =
  | { kind: 'below_threshold'; store_day_total: Money; shortfall: Money }
  | { kind: 'leave_by'; date: DateString }
  | { kind: 'consumable' }

export interface TaxRefund {
  status: TaxRefundStatus
  /** Whose passport: the refund follows the passport. */
  passport_member_id: Id
  store: string
  purchase_date: DateString
  /** 10% or 8% (openapi closed set). */
  tax_rate: '0.10' | '0.08'
  tax_included: Money
  estimated_refund: Money
  /** What actually arrived; null until it did. */
  refunded: Money | null
  refund_method: string | null
  /** computed */
  hints: TaxRefundHint[]
}

export interface Expense extends Versioned {
  date: DateString
  description: string | null
  category: ItemType
  amount: Money
  charged: Money | null
  payers: Payer[]
  split: Split
  item_id: Id | null
  booking_id: Id | null
  tax_refund: TaxRefund | null
  /**
   * computed, settle currency: converted, minus a refund that has arrived.
   * ASSUMPTION: null when it cannot be converted (no `charged` and no agreed
   * rate for its currency); the contract gives no shape for that case.
   */
  effective: Money | null
  /** computed */
  attachment_ids: Id[]
}

/** The agreed rate for one foreign currency. Edit with `If-Match: version`. */
export interface Rate {
  currency: Currency
  /** How much settle currency 1 unit of `currency` is worth. Never parse into a float. */
  rate: Decimal
  version: number
  updated_by_member_id: Id
  updated_at: Timestamp
}

/** computed */
export interface Balance {
  member_id: Id
  paid: Money
  owed: Money
  /** positive = this member should receive */
  net: Money
  pending_refunds: Money
}

export type TransferStatus = 'suggested' | 'sent' | 'confirmed'

export interface Transfer {
  /** null while `status === 'suggested'` (computed, not stored) */
  id: Id | null
  /**
   * ASSUMPTION: a stored transfer carries `version` like every editable entity
   * (confirm and delete send `If-Match`); null while suggested.
   */
  version: number | null
  from_member_id: Id
  to_member_id: Id
  amount: Money
  status: TransferStatus
  /**
   * openapi `StoredTransfer` (`Versioned`): present once marked, absent while
   * suggested. While `sent`, `updated_by_member_id` is who marked it.
   */
  book_id?: Id
  created_at?: Timestamp
  updated_at?: Timestamp
  updated_by_member_id?: Id
}

export type AttachmentRole = 'inbox' | 'voucher' | 'receipt' | 'photo'
export type AttachmentTargetType = 'expense' | 'booking' | 'item' | 'day' | 'book' | 'candidate'

/** Where a 配图 comes from: my own, someone else's (named, with its address) or made by an AI. */
export type PhotoOrigin = 'own' | 'external' | 'ai_generated'

export interface Attachment extends Versioned {
  role: AttachmentRole
  mime: string
  size: number
  filename: string
  taken_at: Timestamp | null
  uploaded_by_member_id: Id
  visibility: 'book' | 'private'
  /** For `day` the id is the date (`YYYY-MM-DD`); for `book` it is the book id. */
  target: { type: AttachmentTargetType; id: Id } | null
  photo: {
    source_name: string
    source_url: string | null
    /** `external` and `ai_generated` are shown inside the book only, never shared or exported. */
    origin: PhotoOrigin
  } | null
  /** computed */
  urls: { content: string; thumb: string }
}

export interface Page extends Versioned {
  title: string
  body_md: string
  sort: string
  kind: 'page' | 'original'
  pinned_date: DateString | null
}

export interface Journal extends Versioned {
  member_id: Id
  date: DateString
  body_md: string
}

export interface Actor {
  member_id: Id
  via: 'web' | 'mcp'
  ai_connection_id: Id | null
  client_name: string | null
}

export type ChangeSetStatus = 'applied' | 'held' | 'reverted' | 'partially_reverted' | 'discarded'
export type ChangeAction = 'create' | 'update' | 'delete' | 'move'

export interface FieldChange {
  name: string
  before: unknown
  after: unknown
}

/** What a change touched, singular. */
export type ChangeEntity =
  | 'book'
  | 'member'
  | 'day'
  | 'item'
  | 'leg'
  | 'booking'
  | 'expense'
  | 'transfer'
  | 'rate'
  | 'page'
  | 'attachment'
  /** Milestone 5: a 手记 entry (data-model.md ChangeSet.ops). */
  | 'journal'
  /** 存一版 / 设为定稿 are change sets too (openapi ChangeOp.entity). */
  | 'snapshot'

export interface ChangeOp {
  id: Id
  entity: ChangeEntity
  /** null for a day, which has no id: see `date`. */
  entity_id: Id | null
  /** Only on a day's operation: which day. */
  date?: DateString | null
  action: ChangeAction
  /** The thing's own title, as its author wrote it; null for things without one, such as legs. */
  title: string | null
  fields: FieldChange[]
  reverted: boolean
}

export interface ChangeSet {
  id: Id
  book_id: Id
  created_at: Timestamp
  actor: Actor
  /** The AI's own sentence (describe_change), as written. null for a web save: the page phrases it from `ops`. */
  summary: string | null
  status: ChangeSetStatus
  /** All operations, even when `ops` is cut short. */
  op_count: number
  pre_snapshot_id: Id | null
  /** Every operation on GET /changes/{id}; at most the first 20 in the list (GET /changes). */
  ops: ChangeOp[]
}

export type SnapshotKind = 'auto_ai' | 'auto_daily' | 'auto_restore' | 'auto_import' | 'manual' | 'final'

export interface Snapshot {
  id: Id
  book_id: Id
  created_at: Timestamp
  kind: SnapshotKind
  /** null for automatic snapshots: the page names them from `kind`, time and actor. */
  name: string | null
  created_by_member_id: Id | null
  change_set_id: Id | null
  is_current_final: boolean
  /** computed */
  diff_to_now: number
}

export interface AIConnection {
  id: Id
  client_name: string
  book_ids: Id[]
  access: 'read' | 'write'
  can_create_books: boolean
  hold_changes: boolean
  last_used_at: Timestamp | null
}

export interface ShareLink {
  enabled: boolean
  token: string | null
  expires_at: Timestamp | null
  mode: 'live' | 'final'
  include: {
    ledger: boolean
    tax_refunds: boolean
    stay_names: boolean
  }
}

export type AttentionKind =
  | 'booking_due'
  /** An undecided item whose `decide_by` is past or within three days; `date` is that day. */
  | 'decision_due'
  | 'free_cancel_due'
  | 'sale_opens'
  | 'transfer_to_confirm'
  /** The recipient confirmed or recorded my payment, within the last 7 days. */
  | 'transfer_received'
  | 'expense_changed'
  | 'held_change_set'
  | 'restored'
  | 'final_set'
  | 'approval_needed'
  /** One per book for my files waiting in 待整理, with `count`; target the newest file, no subject. */
  | 'inbox_pending'

export type AttentionTargetType =
  'booking' | 'item' | 'transfer' | 'expense' | 'change_set' | 'snapshot' | 'book' | 'member' | 'attachment'

/**
 * computed. No ready-made sentence: the page phrases it from `kind`
 * (lib/attention.ts, words in copy/) and decides where it leads.
 */
export interface Attention {
  kind: AttentionKind
  target: { book_id: Id; type: AttentionTargetType; id: Id }
  /** Title of the thing it is about, as its author wrote it. */
  subject: string | null
  /** The date that matters, e.g. the last day to book. */
  date: DateString | null
  /** Who caused it. */
  actor_member_id: Id | null
  /** `inbox_pending` only: how many of my files wait in 待整理 in that book (openapi 0.7.0). */
  count?: number
  /** `booking_due` only: its last day has passed (openapi 0.13.0). */
  overdue?: boolean
  /**
   * There only when the reminder went to everyone because whoever it was meant for cannot act
   * (openapi 0.13.0): that member, or null when nobody was assigned.
   */
  assignee_member_id?: Id | null
}

// ---------------------------------------------------------------------------
// B. Composite shapes (data-model.md 组合结构, api.md)
// ---------------------------------------------------------------------------

/** `{"items": [...], "next_cursor": "..."}` — api.md "列表". */
export interface ListResponse<T> {
  items: T[]
  next_cursor: string | null
}

/** GET /me */
export interface Me extends User {
  csrf_token: string
}

/** Each item of GET /books. */
export interface BookListEntry extends Book {
  members: Pick<Member, 'id' | 'name' | 'color' | 'claimed' | 'avatar_url'>[]
}

/** GET /books/{book_id} */
export interface BookOverview {
  book: Book
  members: Member[]
  days: DaySummary[]
  counts: {
    /** the viewer's own inbox (private) */
    inbox: number
    bookings_todo: number
    bookings_total: number
  }
}

/** A day's summary: the Day plus where we sleep that night and how many items it has. */
export interface DaySummary extends Day {
  stay_title: string | null
  item_count: number
}

export type DayCheckKind = 'tight_connection' | 'long_transit' | 'late_return'

/** 检查提示 (product design §5.5) as codes; the front end words them. */
export interface DayCheck {
  kind: DayCheckKind
  item_id: Id | null
  /** minutes over / total minutes, depending on kind */
  minutes: number | null
}

/** GET /books/{book_id}/days/{date} */
export interface DayDetail {
  day: DaySummary
  items: Item[]
  legs: Leg[]
  checks: DayCheck[]
}

/** GET and PUT /books/{book_id}/invite */
export interface InviteState {
  enabled: boolean
  /** null while the link is off */
  url: string | null
}

/** GET /invites/{token}. Works without login. */
export interface InviteCover {
  title: string
  start_date: DateString
  end_date: DateString
  /** The inviter's name in this book. */
  invited_by: string
  /** People already in the book. */
  members: Pick<Member, 'name' | 'color'>[]
  /** Names nobody has claimed yet. */
  unclaimed: Pick<Member, 'id' | 'name' | 'color'>[]
  /** The book's id when the visitor is logged in and already a member; otherwise null. */
  my_book_id: Id | null
}

/** POST /invites/{token}/accept (200 when already a member, same shape). */
export interface AcceptInviteResult {
  book_id: Id
  member_id: Id
}

export type TrashEntity = 'item' | 'leg' | 'booking' | 'expense' | 'page' | 'attachment'

/** Each item of GET /books/{book_id}/trash. */
export interface TrashEntry {
  entity: TrashEntity
  /** This deletion; restore with it. */
  id: Id
  /** The thing that was deleted. */
  entity_id: Id
  /** The thing's own title; null for things without one, such as legs. */
  title: string | null
  deleted_at: Timestamp
  /** Until when it can be restored. */
  expires_at: Timestamp
  deleted_by_member_id: Id | null
}

/**
 * One operation's outcome of a revert (openapi RevertOpOutcome): `reverted`,
 * or `skipped` because it was changed since (`changed_since`) or the money
 * has been settled since (`settled`).
 */
export type RevertOpOutcome = components['schemas']['RevertOpOutcome']

/**
 * The answer to a revert: the change set the revert made, or null (and no
 * `X-Change-Set` header) when nothing could be reverted, plus one outcome per operation.
 */
export type RevertResult = components['schemas']['RevertResult']

/** Expected refunds in the settle currency (openapi 0.13.0). `shared` and `mine` overlap: never add them up. */
export type RefundSummary = components['schemas']['RefundSummary']

/** GET /books/{id}/balances */
export interface BalanceSummary {
  /** One per member. */
  balances: Balance[]
  /** Mine: positive = the others owe me. */
  my_net: Money
  /** What this trip cost me in all, personal expenses included. */
  my_spent: Money
  /** Every refund on its way that I can see. The pages show `refund_summary`, which tells them apart. */
  pending_refunds: Money
  refund_summary: RefundSummary
  /** Who should pay next: who has paid least so far. */
  suggested_payer_member_id: Id | null
  settled: boolean
}

/** GET /books/{id}/settlement: suggested transfers first, then the marked ones. */
export interface Settlement {
  transfers: Transfer[]
  settled: boolean
}

/** GET /books/{id}/rates */
export interface RateTable {
  settle_currency: Currency
  rates: Rate[]
  /** Currencies used in expenses that have no agreed rate yet. */
  missing: Currency[]
}

/** One line of the budget: an estimate (a range, may be absent) and the actual. Settle currency. */
export interface BudgetLine {
  estimate: MoneyRange | null
  actual: Money
}

/** GET /books/{id}/budget */
export interface Budget {
  total: BudgetLine
  by_day: (BudgetLine & { date: DateString })[]
  by_category: (BudgetLine & { category: ItemType })[]
  by_member: (BudgetLine & { member_id: Id })[]
}

/** One passport's purchases on the tax-refund list. */
export interface TaxRefundGroup {
  passport_member_id: Id
  expenses: Expense[]
  estimated: Money
  refunded: Money
}

/** GET /books/{id}/tax-refunds */
export interface TaxRefundOverview {
  totals: {
    pending_customs: Money
    customs_confirmed: Money
    refunded: Money
  }
  groups: TaxRefundGroup[]
  /** The day we fly home. */
  departure_date: DateString
  /** Which rules file, e.g. `jp`. */
  rules: string
  refund_summary: RefundSummary
}

/** The 202 body when an AI's write is held for its owner to confirm. */
export interface HeldResult {
  change_set_id: Id
  status: 'held'
}
