import type { Expense, Money } from '@/api/types'
import { addDays, todayIn } from '@/lib/time'
import { db } from '../db'
import { SAMPLE_LEDGER } from './sampleLedger'
import { SAMPLE, TIMEZONE } from './sampleTrip'

/**
 * The `payee` mock scenario (openapi 0.13.0), to look at in the browser: the
 * 示例之旅 as 小禾 sees it, whom the others owe — 已收到 in 怎么结清; a payment
 * of 小禾's that 阿树 confirmed, a booking overdue and meant for 团团 (who has
 * not logged in) and one nobody claimed in 和你有关; and two refunds in
 * dollars that cannot be counted, one for want of a rate and one of a threshold.
 */
export function seedPayee(): void {
  const { me, he } = SAMPLE.members
  const book = db.books.find((b) => b.id === SAMPLE.bookId)
  if (book) book.me = he
  const at = new Date().toISOString()
  db.transfers.push({
    id: '0195f000-0000-7000-8000-000000000c11',
    book_id: SAMPLE.bookId,
    version: 2,
    created_at: at,
    updated_at: at,
    updated_by_member_id: me,
    from_member_id: he,
    to_member_id: me,
    amount: { amount: 3000, currency: 'CNY' },
    status: 'confirmed',
  })
  const dinner = db.bookings.find((b) => b.id === SAMPLE.bookings.dinner)
  if (dinner) dinner.due_date = addDays(todayIn(TIMEZONE), -1)

  const snacks = db.expenses.find((e) => e.id === SAMPLE_LEDGER.expenses.snacks)
  if (!snacks) return
  const usd = (amount: number): Money => ({ amount, currency: 'USD' })
  const refund = (status: 'pending_customs' | 'customs_confirmed'): Expense['tax_refund'] => ({
    status,
    passport_member_id: he,
    store: '示例机场免税店',
    purchase_date: snacks.date,
    tax_rate: '0.10',
    tax_included: usd(2500),
    estimated_refund: usd(227),
    refunded: null,
    refund_method: null,
    hints: [],
  })
  snacks.tax_refund = refund('customs_confirmed')
  db.expenses.push({
    ...snacks,
    id: '0195f000-0000-7000-8000-000000000c12',
    description: '机场买的明信片',
    tax_refund: refund('pending_customs'),
  })
}
