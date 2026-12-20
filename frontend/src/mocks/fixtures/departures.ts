import { db } from '../db'
import { SAMPLE } from './sampleTrip'

/**
 * The `departures` mock scenario (openapi 0.7.0 transfer rights), to look at
 * in the browser: 小禾 has left the 示例之旅 and 团团 has logged in, and four
 * transfers wait in 怎么结清 — 小禾's own 已转 to 团团 (anyone still in the
 * book may take it back), 团团's 已转 to 小禾 (anyone may confirm it for
 * 小禾), my 已转 to 小禾 from before 小禾 left (mine to take back, also after
 * I leave), and my one-step payment to 小禾 after 小禾 left (only I may take
 * it back).
 */
export function seedDepartures(): void {
  const { me, he, tuan } = SAMPLE.members
  const xiaohe = db.members.find((m) => m.id === he)
  if (xiaohe) xiaohe.status = 'left'
  const tuantuan = db.members.find((m) => m.id === tuan)
  if (tuantuan) tuantuan.claimed = true
  const at = (minutesAgo: number) => new Date(Date.now() - minutesAgo * 60_000).toISOString()
  const transfer = (id: string, from: string, to: string, amount: number, by: string, status: 'sent' | 'confirmed') => {
    db.transfers.push({
      id,
      book_id: SAMPLE.bookId,
      version: 1,
      created_at: at(90),
      updated_at: at(90),
      updated_by_member_id: by,
      from_member_id: from,
      to_member_id: to,
      amount: { amount, currency: 'CNY' },
      status,
    })
    db.transferMarks.set(id, { marker: by, oneStep: status === 'confirmed' })
  }
  transfer('0195f000-0000-7000-8000-000000000c01', he, tuan, 12000, he, 'sent')
  transfer('0195f000-0000-7000-8000-000000000c02', tuan, he, 8000, tuan, 'sent')
  transfer('0195f000-0000-7000-8000-000000000c03', me, he, 5000, me, 'sent')
  transfer('0195f000-0000-7000-8000-000000000c04', me, he, 3000, me, 'confirmed')
}
