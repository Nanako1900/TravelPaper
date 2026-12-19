import type { ReactNode } from 'react'
import type { PublicBook, PublicDay } from '@/api/book.types'
import { Figure, MemberAvatar } from '@/components/ui'
import { copy } from '@/copy'
import { formatMoney } from '@/lib/money'
import { dateRange, formatDateSpan, formatDayLabel } from '@/lib/time'
import { anchor, nightsOf, routeOf, splitPages, staysByNight } from './readerLogic'
import { PageBody, ReaderDay } from './ReaderDay'
import './print.css'

const r = copy.book.reader

function Cover({ book, children }: { book: PublicBook; children?: ReactNode }) {
  const cities = routeOf(book.days)
  const days = dateRange(book.start_date, book.end_date).length
  return (
    <header className="flex flex-col gap-4 pt-6">
      <p className="m-0 text-label tracking-[0.2em] text-ink-3">{r.eyebrow}</p>
      <h1 className="m-0 font-serif text-display font-bold">{book.title}</h1>
      <p className="m-0 text-[16px] text-ink-2 tabular">
        {r.dates(formatDateSpan(book.start_date, book.end_date), days, nightsOf(book))}
      </p>
      {cities.length > 0 && <p className="m-0 font-serif text-[18px] text-ink-2">{r.route(cities)}</p>}
      <ul aria-label={copy.common.members(book.members.length)} className="m-0 flex list-none flex-wrap gap-3 p-0">
        {book.members.map((m) => (
          <li key={m.id} className="flex items-center gap-1.5 text-[14px]">
            <MemberAvatar member={{ ...m, claimed: true }} size="sm" />
            {m.name}
          </li>
        ))}
      </ul>
      <Figure
        src={book.cover_photo?.url}
        alt={book.title}
        source={book.cover_photo?.source_name}
        sourceUrl={book.cover_photo?.source_url}
      />
      {children}
    </header>
  )
}

function Toc({ book, freePages }: { book: PublicBook; freePages: { id: string; title: string }[] }) {
  return (
    <nav aria-label={r.toc} className="rounded-card border border-line bg-surface p-card print:hidden">
      <h2 className="m-0 mb-2 font-serif text-[18px] font-bold">{r.toc}</h2>
      <ol className="m-0 flex list-none flex-col p-0 text-[15px]">
        <li>
          <a href={`#${anchor.overview}`} className="flex min-h-target items-center">
            {r.overview}
          </a>
        </li>
        {book.days.map((d, i) => (
          <li key={d.date}>
            <a href={`#${anchor.day(d.date)}`} className="flex min-h-target items-center gap-2">
              <span className="font-semibold">{r.dayNumber(i + 1)}</span>
              <span className="text-ink-2">
                {[formatDayLabel(d.date), d.city, d.title].filter(Boolean).join(' · ')}
              </span>
            </a>
          </li>
        ))}
        {freePages.map((p) => (
          <li key={p.id}>
            <a href={`#${anchor.page(p.id)}`} className="flex min-h-target items-center">
              {p.title}
            </a>
          </li>
        ))}
        {(book.spending || book.tax_refunds) && (
          <li>
            <a href={`#${anchor.spending}`} className="flex min-h-target items-center">
              {r.spending}
            </a>
          </li>
        )}
      </ol>
    </nav>
  )
}

function Overview({ book }: { book: PublicBook }) {
  const stays = staysByNight(book.days)
  return (
    <section id={anchor.overview} aria-labelledby={`${anchor.overview}-t`} className="flex flex-col gap-3">
      <h2 id={`${anchor.overview}-t`} className="m-0 font-serif text-[22px] leading-8 font-bold">
        {r.overview}
      </h2>
      <p className="m-0 text-[16px]">
        {[r.overviewPeople(book.members.length), r.overviewNights(nightsOf(book))].join(' · ')}
      </p>
      {stays.length > 0 && (
        <>
          <h3 className="m-0 text-[15px] font-semibold text-ink-2">{r.staysHeading}</h3>
          <dl className="m-0 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-[15px]">
            {stays.map((s) => (
              <div key={s.date} className="contents">
                <dt className="text-ink-3 tabular">{formatDayLabel(s.date)}</dt>
                <dd className="m-0">
                  {s.kind === 'named' ? s.title : s.kind === 'withheld' ? r.stayHidden : r.stayNone}
                </dd>
              </div>
            ))}
          </dl>
        </>
      )}
    </section>
  )
}

function Spending({ book }: { book: PublicBook }) {
  const s = book.spending
  const t = book.tax_refunds
  if (!s && !t) return null
  const fm = (m: { amount: number; currency: string }) => formatMoney(m, book)
  return (
    <section
      id={anchor.spending}
      aria-labelledby={`${anchor.spending}-t`}
      className="flex flex-col gap-3 border-t border-line pt-6"
    >
      <h2 id={`${anchor.spending}-t`} className="m-0 font-serif text-[22px] leading-8 font-bold">
        {r.spending}
      </h2>
      <dl className="m-0 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-[15px] tabular">
        {s && (
          <>
            <dt className="text-ink-3">{r.spendingTotal}</dt>
            <dd className="m-0 font-semibold">{fm(s.total)}</dd>
            <dt className="text-ink-3">{r.spendingPerPerson}</dt>
            <dd className="m-0">{fm(s.per_person)}</dd>
            {s.by_category.map((c) => (
              <div key={c.category} className="contents">
                <dt className="text-ink-3">{copy.itinerary.types[c.category]}</dt>
                <dd className="m-0">{fm(c.actual)}</dd>
              </div>
            ))}
          </>
        )}
        {t && (
          <>
            <dt className="text-ink-3">{`${r.taxRefunds} · ${r.taxPending}`}</dt>
            <dd className="m-0">{fm(t.pending_customs)}</dd>
            <dt className="text-ink-3">{`${r.taxRefunds} · ${r.taxConfirmed}`}</dt>
            <dd className="m-0">{fm(t.customs_confirmed)}</dd>
            <dt className="text-ink-3">{`${r.taxRefunds} · ${r.taxRefunded}`}</dt>
            <dd className="m-0">{fm(t.refunded)}</dd>
          </>
        )}
      </dl>
    </section>
  )
}

export interface ReadingViewProps {
  book: PublicBook
  /** Under the cover: the version line, the actions (in-app) or the 定稿 note (public). */
  coverExtra?: ReactNode
  /** In-app: "改" for a day. */
  dayEditLink?: (day: PublicDay, n: number) => ReactNode
  /** In-app: "写我的手记" for a day. */
  journalAction?: (day: PublicDay) => ReactNode
  /** In-app: "改页面" next to the free pages heading. */
  pagesAction?: ReactNode
}

/**
 * The book as something you read (product design §7.1, §7.2): cover, table of
 * contents, overview, each day with its pages and journals, the free pages.
 * The same view serves the in-app 旅书 and the public read-only page.
 */
export function ReadingView({ book, coverExtra, dayEditLink, journalAction, pagesAction }: ReadingViewProps) {
  const { byDate, free } = splitPages(
    book.pages,
    book.days.map((d) => d.date),
  )
  return (
    <article className="tp-reader flex flex-col gap-8 px-page pb-10 text-[16px] leading-[1.8]">
      <Cover book={book}>{coverExtra}</Cover>
      <Toc book={book} freePages={free} />
      <Overview book={book} />
      {book.days.map((d, i) => (
        <ReaderDay
          key={d.date}
          day={d}
          n={i + 1}
          members={book.members}
          pages={byDate.get(d.date) ?? []}
          editLink={dayEditLink?.(d, i + 1)}
          journalAction={journalAction?.(d)}
        />
      ))}
      {(free.length > 0 || pagesAction) && (
        <section
          id={anchor.pages}
          aria-labelledby={`${anchor.pages}-t`}
          className="flex flex-col gap-6 border-t border-line pt-6"
        >
          <div className="flex items-baseline justify-between gap-3">
            <h2 id={`${anchor.pages}-t`} className="m-0 font-serif text-[24px] leading-8 font-bold">
              {r.pages}
            </h2>
            {pagesAction}
          </div>
          {free.length === 0 && <p className="m-0 text-ink-3">{r.pagesEmpty}</p>}
          {free.map((p) => (
            <PageBody key={p.id} page={p} level={3} />
          ))}
        </section>
      )}
      <Spending book={book} />
    </article>
  )
}
