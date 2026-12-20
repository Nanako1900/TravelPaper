import { useTaxRefunds } from '@/api/ledger'
import type { Book, Member } from '@/api/types'
import { Reveal } from '@/components/ui'
import { DepartureBlock } from '@/features/ledger/taxRefund/DepartureBlock'
import { departureCountdown } from '@/features/ledger/taxRefund/departure'

/**
 * 回程那天和前一天，今天 pins "出境前先办退税" (product design §6.8): the
 * same block as the 退税 page. Asks for the list only in that window.
 */
export function TaxRefundPin({ book, members, today }: { book: Book; members: Member[]; today: string }) {
  const near = departureCountdown(today, book.end_date) !== null
  return near ? <Pin book={book} members={members} today={today} /> : null
}

function Pin({ book, members, today }: { book: Book; members: Member[]; today: string }) {
  const refunds = useTaxRefunds(book.id)
  // Pinned at the top: when its answer comes after the page's, it opens instead of jumping in.
  return (
    <Reveal show={refunds.data !== undefined}>
      {refunds.data && <DepartureBlock book={book} members={members} data={refunds.data} today={today} />}
    </Reveal>
  )
}
