import { Link } from 'react-router'
import { useAttention } from '@/api/attention'
import type { Book, Member } from '@/api/types'
import { Reveal, SectionHeading } from '@/components/ui'
import { copy } from '@/copy'
import { attentionPath, attentionText, mergeAttention } from '@/lib/attention'

const t = copy.today.attention

/**
 * 和你有关 (product design §4.4): this book's reminders only, from GET
 * /me/attention (every page of it), worded by lib/attention, each leading to
 * its page; the files waiting in 待整理 as one line. Nothing when there are none.
 * Its answer can come after the page's: then it opens smoothly (Reveal).
 */
export function AttentionCard({
  book,
  members,
  withoutInbox = false,
}: {
  book: Book
  members: Member[]
  /** The page shows 待整理 in its own card already. */
  withoutInbox?: boolean
}) {
  const attention = useAttention()
  const mine = (attention.data?.items ?? []).filter(
    (a) => a.target.book_id === book.id && !(withoutInbox && a.kind === 'inbox_pending'),
  )
  const who = (id: string) => (id === book.me ? copy.common.you : (members.find((m) => m.id === id)?.name ?? null))
  // A kind this version has no words for is left out, not shown as an empty line.
  const items = mergeAttention(mine).flatMap((a) => {
    const text = attentionText(a, who)
    return text === null ? [] : [{ a, text }]
  })
  if (attention.isError) {
    return (
      <p role="status" className="mx-page mt-5 mb-0 text-secondary text-ink-3">
        {t.failed}
      </p>
    )
  }
  return (
    <Reveal show={items.length > 0}>
      <section aria-labelledby="attention-h" className="flex flex-col gap-3 px-page pt-6">
        <SectionHeading id="attention-h">{t.heading}</SectionHeading>
        <ul className="m-0 flex list-none flex-col rounded-card border border-line bg-attention-faint p-0">
          {items.map(({ a, text }, i) => (
            <li
              key={`${a.kind}:${a.target.type}:${a.target.id}:${i}`}
              className="border-b border-divider last:border-b-0"
            >
              <Link
                to={attentionPath(a)}
                className="flex min-h-target items-center px-4 py-3 text-[14px] font-medium text-attention no-underline hover:underline"
              >
                {text}
              </Link>
            </li>
          ))}
        </ul>
      </section>
    </Reveal>
  )
}
