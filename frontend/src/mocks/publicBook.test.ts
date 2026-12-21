import { describe, expect, it } from 'vitest'
import type { PublicBook } from '@/api/book.types'
import { db } from './db'
import { SAMPLE_BOOK } from './fixtures/sampleBook'
import { SAMPLE } from './fixtures/sampleTrip'

const SECRETS = {
  confirmation: 'CONF-SECRET-7781',
  reservation: 'RESV-SECRET-5512',
  seats: 'SEAT-SECRET-3C',
  personal: 'PERSONAL-SECRET-SCARF',
  shared: 'SHARED-EXPENSE-SECRET',
  attachment: 'ATTACH-SECRET-0001',
  bookingNote: 'BOOKING-NOTE-SECRET',
  room: 'ROOM-SECRET-TWIN',
}

/** Every key the public payload may carry (data-model.md PublicBook and its parts). */
const ALLOWED = new Set([
  ...['title', 'start_date', 'end_date', 'timezone', 'local_currency', 'settle_currency', 'mode', 'final_set_at'],
  ...['members', 'cover_photo', 'days', 'pages', 'spending', 'tax_refunds'],
  ...['id', 'name', 'color'],
  ...['url', 'source_name', 'source_url', 'origin'],
  ...['date', 'city', 'stay_title', 'stay_withheld', 'photo', 'items', 'legs', 'journals'],
  ...['time', 'kind', 'start', 'end', 'label', 'type', 'note', 'place', 'address', 'maps_url', 'links'],
  ...[
    'highlight',
    'undecided',
    'transport',
    'stay',
    'withheld',
    'from',
    'to',
    'service',
    'number',
    'depart_time',
    'arrive_time',
  ],
  ...['check_in_date', 'check_out_date'],
  ...['from_item_id', 'to_item_id', 'mode', 'line', 'minutes'],
  ...['member_id', 'body_md', 'pinned_date'],
  ...['total', 'per_person', 'by_category', 'category', 'actual', 'amount', 'currency'],
  ...['pending_customs', 'customs_confirmed', 'refunded'],
])

function keysOf(value: unknown, out = new Set<string>()): Set<string> {
  if (Array.isArray(value)) value.forEach((v) => keysOf(v, out))
  else if (value && typeof value === 'object') {
    for (const [k, v] of Object.entries(value)) {
      out.add(k)
      keysOf(v, out)
    }
  }
  return out
}

/** Fill the 示例之旅 with private things a member could have written. */
function plantSecrets() {
  for (const b of db.bookings) {
    b.confirmation_no = SECRETS.confirmation
    b.note = SECRETS.bookingNote
  }
  for (const i of db.items) {
    i.attachment_ids = [SECRETS.attachment]
    if (i.stay) Object.assign(i.stay, { confirmation_no: SECRETS.confirmation, room: SECRETS.room })
    if (i.type === 'transport') {
      i.transport = {
        from: '雾川',
        to: '星原',
        service: '特急',
        number: '3',
        depart_time: '11:12',
        arrive_time: '13:00',
        seat_class: null,
        pax: 2,
        fare: { amount: 4200, currency: 'JPY' },
        booking_rule: null,
        reservation_no: SECRETS.reservation,
        seats: SECRETS.seats,
        pickup: null,
      }
    }
  }
  const personal = db.expenses.find((e) => e.split.mode === 'personal')
  const shared = db.expenses.find((e) => e.split.mode !== 'personal')
  if (!personal || !shared) throw new Error('fixture needs both kinds of expense')
  personal.description = SECRETS.personal
  personal.attachment_ids = [SECRETS.attachment]
  shared.description = SECRETS.shared
}

async function fetchPublic(): Promise<{ status: number; body: unknown }> {
  const res = await fetch(`http://localhost/api/v1/public/books/${SAMPLE_BOOK.shareToken}`)
  return { status: res.status, body: (await res.json()) as unknown }
}

describe('GET /public/books/{token} (mock)', () => {
  it.each([
    ['the defaults', false],
    ['every optional part switched on', true],
  ])('carries none of the private things with %s', async (_, allOn) => {
    plantSecrets()
    const share = db.shares.get(SAMPLE.bookId)
    if (!share) throw new Error('fixture share')
    if (allOn) {
      share.include = { stay_names: true, journals: false, ledger: true, tax_refunds: true }
    }
    const { status, body } = await fetchPublic()
    expect(status).toBe(200)
    const text = JSON.stringify(body)
    for (const secret of Object.values(SECRETS)) expect(text).not.toContain(secret)
    // Pasted originals stay home; ledger rows and invite tokens never leave.
    expect(text).not.toContain('ORIGINAL-ONLY-0001')
    expect(text).not.toContain(SAMPLE.inviteToken)
    // The token the visitor already holds appears only inside the pictures' own addresses.
    expect(text.replace(/\/api\/v1\/public\/books\/[^/"]+\/photos\//g, '')).not.toContain(SAMPLE_BOOK.shareToken)
    const unexpected = [...keysOf(body)].filter((k) => !ALLOWED.has(k))
    expect(unexpected).toEqual([])
    const book = body as PublicBook
    expect(book.spending === null).toBe(!allOn)
    expect(book.days.some((d) => d.items.some((i) => i.withheld))).toBe(!allOn)
  })

  it('keeps the personal expense out of the shared totals', async () => {
    const share = db.shares.get(SAMPLE.bookId)
    if (!share) throw new Error('fixture share')
    share.include.ledger = true
    const before = ((await fetchPublic()).body as PublicBook).spending?.total.amount
    const personal = db.expenses.find((e) => e.split.mode === 'personal')
    if (!personal) throw new Error('fixture')
    personal.amount = { ...personal.amount, amount: personal.amount.amount * 10 }
    personal.payers = [{ member_id: personal.payers[0]?.member_id ?? '', amount: personal.amount.amount }]
    const after = ((await fetchPublic()).body as PublicBook).spending?.total.amount
    expect(after).toBe(before)
  })

  it('answers the same 404 for an unknown, a switched-off and an expired link', async () => {
    const unknown = await fetch('http://localhost/api/v1/public/books/no-such-token')
    const share = db.shares.get(SAMPLE.bookId)
    if (!share) throw new Error('fixture share')
    // The link stops at the stored instant (openapi ShareSettings.expires_at).
    Object.assign(share, { expires_on: '2000-01-01', expires_at: '2000-01-01T15:00:00Z' })
    const expired = await fetchPublic()
    Object.assign(share, { expires_on: null, expires_at: null })
    share.enabled = false
    const off = await fetchPublic()
    expect(unknown.status).toBe(404)
    expect(expired).toEqual(off)
    expect(await unknown.json()).toEqual(off.body)
  })
})
