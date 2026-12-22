// Compile actual assignments and callback inference, not just declarations.
// The API source is generated beside this file in a temporary directory.
import type { components, operations } from "./api"

type S = components["schemas"]

type Exchange = operations["exchangeAppSession"]
declare const code: string, verifier: string
const appLogin: Exchange["requestBody"]["content"]["application/json"] = {
  client: "ios", code, code_verifier: verifier, device_name: "模拟器"
}
declare const issued: Exchange["responses"][200]["content"]["application/json"]
const credential: string = issued.token
declare const devices: operations["listAppSessions"]["responses"][200]["content"]["application/json"]
const deviceIds: string[] = devices.items.filter(d => !d.current).map(d => d.id)
// @ts-expect-error - session management must never return a reusable credential
const leaked = devices.items[0].token
const webDev: S["DevLoginInput"] = { name: "阿树" }
const appDev: S["DevLoginInput"] = { ...webDev, client: "ios", device_name: "模拟器" }

declare const member: S["Member"]
declare const book: S["BookListEntry"]
declare const day: S["DaySummary"]
declare const booking: S["Booking"]
declare const trash: S["TrashEntry"]
declare const attention: S["Attention"]
declare const group: S["ChangeSetListEntry"]

const members: S["MemberList"] = { items: [member], next_cursor: null }
const books: S["BookList"] = { items: [book], next_cursor: null }
const days: S["DayList"] = { items: [day], next_cursor: null }
const bookings: S["BookingList"] = { items: [booking], next_cursor: null }
const deleted: S["TrashList"] = { items: [trash], next_cursor: null }
const alerts: S["AttentionList"] = { items: [attention], next_cursor: null }
const changes: S["ChangeSetList"] = { items: [group], next_cursor: null }
const names: string[] = members.items.map(row => row.name)
const titles: string[] = books.items.map(row => row.title)
const dates: string[] = days.items.map(row => row.date)
const ids: string[] = [...bookings.items].map(row => row.id)
const trashIds: string[] = deleted.items.map(row => row.id)
const kinds: string[] = alerts.items.map(row => row.kind)
const counts: number[] = changes.items.map(row => row.op_count)

// Incompatible page items must stay incompatible.
// @ts-expect-error - a member has no date
const wrong: S["DayList"] = members

const conflict = <T>(current: T) => ({
  code: "version_conflict", message: "version conflict", details: { current }
} as const)

declare const item: S["Item"]
declare const leg: S["Leg"]
const memberConflict: S["MemberVersionConflict"] = conflict(member)
const bookConflict: S["BookVersionConflict"] = conflict(book)
const itemConflict: S["ItemVersionConflict"] = conflict(item)
const dayConflict: S["DayVersionConflict"] = conflict(day)
const legConflict: S["LegVersionConflict"] = conflict(leg)
const bookingConflict: S["BookingVersionConflict"] = conflict(booking)
const writer: string = memberConflict.details.current.updated_by_member_id
// @ts-expect-error - a leg cannot supply the current member
const wrongCurrent: S["MemberVersionConflict"] = conflict(leg)

declare const expense: S["Expense"]
declare const transfer: S["StoredTransfer"]
declare const rate: S["Rate"]
const expenses: S["ExpenseList"] = { items: [expense], next_cursor: null }
const amounts: (number | undefined)[] = expenses.items.map(e => e.effective?.amount)
const expenseConflict: S["ExpenseVersionConflict"] = conflict(expense)
const transferConflict: S["StoredTransferVersionConflict"] = conflict(transfer)
const rateConflict: S["RateVersionConflict"] = conflict(rate)
const refundPatch: S["ExpensePatch"] = {tax_refund: {status: "customs_confirmed"}}
// @ts-expect-error - an unrecorded suggestion has no concurrency version
const suggestion: S["StoredTransfer"] = { ...transfer, id: null, status: "suggested" }

declare const page: S["Page"]
declare const journal: S["Journal"]
declare const link: S["ShareSettings"]
declare const shared: S["PublicBook"]
const pageConflict: S["PageVersionConflict"] = conflict(page)
const journalConflict: S["JournalVersionConflict"] = conflict(journal)
const linkConflict: S["ShareSettingsVersionConflict"] = conflict(link)
const published: string[] = shared.pages.map(p => p.body_md)
const itinerary: (string | null)[][] = shared.days.map(d => d.items.map(i => i.title))
// @ts-expect-error - a public page has no edit history
const lastWriter = shared.pages[0].updated_by_member_id
// @ts-expect-error - the public response never contains individual expenses
const individualExpenses = shared.expenses
