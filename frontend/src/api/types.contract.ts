/**
 * Type-level guard: the hand-written types in types.ts must stay in step with
 * openapi.yaml (through schema.gen.ts). Nothing here runs; `tsc -b` fails as
 * soon as a hand-written type and the generated one disagree.
 *
 * - `Reads`: what the server sends (the generated type) must fit what the
 *   page reads (the hand-written type). Catches a field the page relies on
 *   that the server no longer sends, or sends with another type.
 * - `Sends`: what the page sends (a hand-written body) must be a valid
 *   request body for the server.
 * - `Same`: closed sets (enums) must be exactly the same, both ways, so a
 *   value openapi adds (or drops) shows up here.
 *
 * When this fails after `npm run gen:api`, change types.ts (or, better, make
 * the hand-written type an alias of the generated one) — not this file.
 */
import type { components } from './schema.gen'
import type { DayJournal, SharePatch } from './book.types'
import type { MarkBookedBody, BookingPatch, NewBooking } from './bookings'
import type { CreateBookInput } from './books'
import type { DayPatch } from './days'
import type { ExpenseCreate, ExpensePatch } from './expenses'
import type { ItemCreate, ItemPatch } from './items'
import type * as T from './types'

type S = components['schemas']

/** `true` when every value of `Server` is a valid `Hand`. */
type Reads<Server, Hand> = [Server] extends [Hand] ? true : { server: Server; hand: Hand }
/** `true` when every body the page builds is one the server accepts. */
type Sends<Hand, Server> = [Hand] extends [Server] ? true : { hand: Hand; server: Server }
/**
 * openapi-typescript marks a request field with a `default` as required; the
 * server fills it in when left out. `K` lists those fields.
 */
type Defaulted<X, K extends keyof X> = Omit<X, K> & Partial<Pick<X, K>>
/** `true` when both sets are the same. */
type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : { a: A; b: B }) : { a: A; b: B }
type Check<V extends true> = V

export type ContractChecks = [
  // Entities the server sends.
  Check<Reads<S['User'], T.User>>,
  Check<Reads<S['Me'], T.Me>>,
  Check<Reads<S['Book'], T.Book>>,
  Check<Reads<S['Member'], T.Member>>,
  Check<Reads<S['BookListEntry'], T.BookListEntry>>,
  Check<Reads<S['BookOverview'], T.BookOverview>>,
  Check<Reads<S['Day'], T.Day>>,
  Check<Reads<S['DaySummary'], T.DaySummary>>,
  Check<Reads<S['DayCheck'], T.DayCheck>>,
  Check<Reads<S['DayDetail'], T.DayDetail>>,
  Check<Reads<S['Item'], T.Item>>,
  Check<Reads<S['Candidate'], T.Candidate>>,
  Check<Reads<S['Leg'], T.Leg>>,
  Check<Reads<S['Booking'], T.Booking>>,
  Check<Reads<S['Expense'], T.Expense>>,
  Check<Reads<S['TaxRefund'], T.TaxRefund>>,
  Check<Reads<S['Rate'], T.Rate>>,
  Check<Reads<S['RateTable'], T.RateTable>>,
  Check<Reads<S['Balance'], T.Balance>>,
  Check<Reads<S['BalanceSummary'], T.BalanceSummary>>,
  Check<Reads<S['Transfer'], T.Transfer>>,
  Check<Reads<S['Settlement'], T.Settlement>>,
  Check<Reads<S['Budget'], T.Budget>>,
  Check<Reads<S['TaxRefundOverview'], T.TaxRefundOverview>>,
  Check<Reads<S['Attachment'], T.Attachment>>,
  Check<Reads<S['Page'], T.Page>>,
  Check<Reads<S['Journal'], T.Journal>>,
  Check<Reads<S['Actor'], T.Actor>>,
  Check<Reads<S['ChangeOp'], T.ChangeOp>>,
  Check<Reads<S['ChangeSet'], T.ChangeSet>>,
  Check<Reads<S['Snapshot'], T.Snapshot>>,
  Check<Reads<S['Attention'], T.Attention>>,
  Check<Reads<S['InviteState'], T.InviteState>>,
  Check<Reads<S['InviteCover'], T.InviteCover>>,
  Check<Reads<S['AcceptInviteResult'], T.AcceptInviteResult>>,
  Check<Reads<S['TrashEntry'], T.TrashEntry>>,
  Check<Reads<S['RevertOpOutcome'], T.RevertOpOutcome>>,
  Check<Reads<S['RevertResult'], T.RevertResult>>,
  Check<Reads<S['HeldResult'], T.HeldResult>>,
  Check<Reads<S['PendingApproval'], T.PendingApproval>>,
  Check<Reads<S['DayJournal'], DayJournal>>,
  // Request bodies the page builds by hand.
  Check<Sends<CreateBookInput, S['CreateBookInput']>>,
  Check<Sends<DayPatch, S['DayPatch']>>,
  Check<
    Sends<
      ItemCreate,
      Defaulted<
        S['ItemCreate'],
        'type' | 'time' | 'links' | 'estimate_per_person' | 'participant_ids' | 'needs_booking' | 'highlight'
      >
    >
  >,
  Check<Sends<ItemPatch, S['ItemPatch']>>,
  Check<Sends<NewBooking, Defaulted<S['NewBooking'], 'status'>>>,
  Check<Sends<BookingPatch, S['BookingPatch']>>,
  Check<Sends<MarkBookedBody, Defaulted<S['MarkBookedBody'], 'record_expense'>>>,
  Check<Sends<ExpenseCreate, S['NewExpense']>>,
  Check<Sends<ExpensePatch, S['ExpensePatch']>>,
  Check<Sends<SharePatch, S['SharePatch']>>,
  // Closed sets.
  Check<Same<S['Member']['status'], T.MemberStatus>>,
  Check<Same<S['ItemType'], T.ItemType>>,
  Check<Same<S['LegMode'], T.LegMode>>,
  Check<Same<S['PhotoSource']['origin'], T.PhotoOrigin>>,
  Check<Same<S['BookingStatus'], T.BookingStatus>>,
  Check<Same<S['Split']['mode'], T.SplitMode>>,
  Check<Same<S['TaxRefund']['status'], T.TaxRefundStatus>>,
  Check<Same<S['Transfer']['status'], T.TransferStatus>>,
  Check<Same<S['Attachment']['role'], T.AttachmentRole>>,
  Check<Same<S['ChangeSetStatus'], T.ChangeSetStatus>>,
  Check<Same<S['ChangeOp']['action'], T.ChangeAction>>,
  Check<Same<S['ChangeOp']['entity'], T.ChangeEntity>>,
  Check<Same<S['Snapshot']['kind'], T.SnapshotKind>>,
  Check<Same<S['Attention']['kind'], T.AttentionKind>>,
  Check<Same<S['AttentionTarget']['type'], T.AttentionTargetType>>,
  Check<Same<S['TrashEntity'], T.TrashEntity>>,
  Check<Same<S['DayCheck']['kind'], T.DayCheckKind>>,
  Check<Same<S['Book']['phase'], T.BookPhase>>,
]
