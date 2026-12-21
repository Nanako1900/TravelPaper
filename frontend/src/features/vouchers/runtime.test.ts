import { QueryClient } from '@tanstack/react-query'
import { afterEach, describe, expect, it } from 'vitest'
import { bookingsQuery } from '@/api/bookings'
import { dayQuery } from '@/api/days'
import { keys } from '@/api/keys'
import { SAMPLE_ATTACHMENTS as A } from '@/mocks/fixtures/sampleAttachments'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { tripDay } from '@/test/sampleData'
import { keepBookVouchers, setVoucherStore, voucherIndex } from './runtime'
import { memoryVoucherStore } from './store'

afterEach(() => setVoucherStore(undefined))

describe('keeping a book’s vouchers', () => {
  it('keeps the vouchers of its bookings and of its itinerary items (a ticket filed on the item)', async () => {
    setVoucherStore(memoryVoucherStore())
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    client.setQueryData(keys.me, { id: SAMPLE.userId })
    await client.fetchQuery(bookingsQuery(SAMPLE.bookId))
    for (const n of [0, 1, 2]) await client.fetchQuery(dayQuery(SAMPLE.bookId, tripDay(n)))

    await keepBookVouchers(client, SAMPLE.bookId)
    const kept = Object.keys(voucherIndex().entries)
    expect(kept).toEqual(expect.arrayContaining([A.hotelVoucher, A.museumTicket, A.trainPdf]))
    // Never a 配图.
    expect(kept).not.toContain(A.museumPhoto)
  })
})
