import { getResponse, http, HttpResponse } from 'msw'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { handlers } from '@/mocks/handlers'
import { api } from '@/mocks/http'
import { server } from '@/mocks/server'

const { me, he } = SAMPLE.members
const receipt = {
  kind: 'receive',
  from_member_id: me,
  to_member_id: he,
  amount: { amount: 2000, currency: 'CNY' },
} as const

/** 已收到 as `owner` from a freshly loaded page: nothing left in memory, only what the browser stored. */
async function receiveAfterReload(owner: string) {
  vi.resetModules()
  const { writeTransfer } = await import('@/api/ledger')
  return writeTransfer(SAMPLE.bookId, receipt, owner)
}

/** The first `lost` answers never arrive, though the server did the work. */
function loseAnswers(lost: number): (string | null)[] {
  const sent: (string | null)[] = []
  server.use(
    http.post(api('/books/:bookId/transfers/received'), async ({ request }) => {
      sent.push(request.headers.get('Idempotency-Key'))
      if (sent.length > lost) return undefined
      await getResponse(handlers, request.clone())
      return HttpResponse.error()
    }),
  )
  return sent
}

describe('the key of 已收到 after a reload', () => {
  beforeEach(() => {
    const book = db.books[0]
    if (book) book.me = he
  })

  it('is the same, so a part of the debt whose answer got lost is recorded once', async () => {
    // CN¥20.00 of the CN¥1,142.02 owed: the server's limit would let a second one through.
    const sent = loseAnswers(1)
    await expect(receiveAfterReload('a')).rejects.toMatchObject({ code: 'network' })
    expect(db.transfers).toHaveLength(1)

    const again = await receiveAfterReload('a')
    expect(again).toMatchObject({ created: true, transfer: { id: db.transfers[0]?.id } })
    expect(sent[1]).toBe(sent[0])
    expect(db.transfers).toHaveLength(1)
  })

  it('is never the one of someone else who used this device', async () => {
    const sent = loseAnswers(3)
    for (const owner of ['a', 'b', 'a']) await receiveAfterReload(owner).catch(() => undefined)
    expect(sent[1]).not.toBe(sent[0])
    expect(sent[2]).toBe(sent[0])
  })
})
