import { Link } from 'react-router'
import { useAttention } from '@/api/attention'
import type { Book, Member } from '@/api/types'
import { SectionHeading } from '@/components/ui'
import { copy } from '@/copy'
import { nameOf } from '@/features/ledger/people'
import { attentionPath, attentionText } from '@/lib/attention'

const t = copy.today.attention

/**
 * 和你有关 (product design §4.4): this book's reminders from GET /me/attention,
 * worded by lib/attention, each leading to its page. Nothing when there are none.
 */
export function AttentionCard({ book, members }: { book: Book; members: Member[] }) {
  const attention = useAttention()
  const items = (attention.data?.items ?? []).filter((a) => a.target.book_id === book.id)
  if (attention.isError) {
    return (
      <p role="status" className="mx-page mt-5 mb-0 text-secondary text-ink-3">
        {t.failed}
      </p>
    )
  }
  if (items.length === 0) return null
  const who = (id: string) => nameOf(id, book.me, members)
  return (
    <section aria-labelledby="attention-h" className="flex flex-col gap-3 px-page pt-6">
      <SectionHeading id="attention-h">{t.heading}</SectionHeading>
      <ul className="m-0 flex list-none flex-col rounded-card border border-line bg-attention-faint p-0">
        {items.map((a, i) => (
          <li
            key={`${a.kind}:${a.target.type}:${a.target.id}:${i}`}
            className="border-b border-divider last:border-b-0"
          >
            <Link
              to={attentionPath(a)}
              className="flex min-h-target items-center px-4 py-3 text-[14px] font-medium text-attention no-underline hover:underline"
            >
              {attentionText(a, who)}
            </Link>
          </li>
        ))}
      </ul>
    </section>
  )
}
