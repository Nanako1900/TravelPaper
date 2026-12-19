import { useEffect, useRef } from 'react'
import { Link } from 'react-router'
import type { Book } from '@/api/types'
import { routes } from '@/app/paths'
import { ButtonLink, Card, PageHeader, SectionHeading } from '@/components/ui'
import { copy } from '@/copy'
import { daysBetween, formatDateSpan } from '@/lib/time'
import { AiPromptCard } from './AiPromptCard'
import { currencyLabel } from './formSchema'

const t = copy.newBook.next

/** Step 2 "怎么把内容放进来": let your AI build it (first), or build it by hand (product design §5.7). */
export function NextSteps({ book }: { book: Book }) {
  const days = daysBetween(book.start_date, book.end_date) + 1
  const ref = useRef<HTMLDivElement>(null)

  // Move focus (and the screen) to the new step so it is announced.
  useEffect(() => ref.current?.focus(), [])

  return (
    <main className="flex flex-col gap-5 pb-10">
      <div ref={ref} tabIndex={-1} className="outline-none">
        <PageHeader eyebrow={t.eyebrow} title={book.title} />
      </div>
      <div className="flex flex-col gap-1 px-page">
        <p className="tabular m-0 text-secondary text-ink-3">
          {t.summary(formatDateSpan(book.start_date, book.end_date), currencyLabel(book.settle_currency))}
        </p>
        <p className="m-0 text-body text-ink-2">{t.empty}</p>
      </div>
      <section aria-labelledby="new-book-next" className="flex flex-col gap-3 px-page">
        <SectionHeading id="new-book-next">{t.heading}</SectionHeading>
        <AiPromptCard title={book.title} bookId={book.id} />
        <Card as="section" aria-labelledby="new-book-manual" className="flex flex-col gap-3">
          <h3 id="new-book-manual" className="m-0 text-section font-bold">
            {t.manual.title}
          </h3>
          <p className="m-0 text-secondary text-ink-2">{t.manual.body(days)}</p>
          <ButtonLink to={routes.day(book.id, book.start_date)} className="self-start">
            {t.manual.open}
          </ButtonLink>
        </Card>
        <p className="m-0 text-secondary text-ink-3">{t.mix}</p>
        <Link to={routes.today(book.id)} className="inline-flex min-h-target items-center self-start font-semibold">
          {t.enter}
        </Link>
      </section>
    </main>
  )
}
