import type { ReactNode } from 'react'
import { Link, useNavigate } from 'react-router'
import { useBookings } from '@/api/bookings'
import { useDay } from '@/api/books'
import type { Book, DayDetail, DaySummary } from '@/api/types'
import { routes } from '@/app/paths'
import { ErrorState, LoadingRegion, SectionHeading, Skeleton, StatusTag, TimelineRow } from '@/components/ui'
import { copy } from '@/copy'
import { clockIn, daysBetween, formatDayLabel } from '@/lib/time'
import { legTo, nowAndNext, stayBooking, todaysBookings } from './dayPosition'
import { NextStop, TodayBookings, TonightStay } from './OnTheRoadCards'

const t = copy.today.during

/** 路上: today's plan, what is next and how to get there, tonight's stay, today's bookings (product design §2). */
interface Props {
  book: Book
  today: string
  days: DaySummary[]
  /** Pinned under the heading: the tax-refund block, reminders, the inbox. */
  top?: ReactNode
}

export function OnTheRoad({ book, today, days, top }: Props) {
  const detail = useDay(book.id, today)
  const summary = days.find((d) => d.date === today)
  return (
    <>
      <section aria-labelledby="road-h" className="flex flex-col gap-1.5 px-page pb-1 pt-6">
        <div className="text-label text-ink-3">
          {t.phaseLine(daysBetween(book.start_date, today) + 1, formatDayLabel(today))}
        </div>
        <h1 id="road-h" className="m-0 text-display font-bold tracking-[-0.01em]">
          {t.heading(summary?.city ?? null, summary?.title ?? null)}
        </h1>
        {summary?.city && summary.title && <p className="m-0 text-[14px] text-ink-2">{summary.title}</p>}
      </section>
      {top}
      {detail.isPending && (
        // Shaped like 下一站 and 今天的安排 (heading, card), so they fill in without moving.
        <LoadingRegion>
          <div className="flex flex-col gap-3 px-page pt-5">
            <Skeleton className="h-6 w-16" />
            <Skeleton className="h-[157px] rounded-card" />
          </div>
          <div className="flex flex-col gap-3 px-page pt-6">
            <Skeleton className="my-2.5 h-6 w-20" />
            <Skeleton className="h-[414px] rounded-card" />
          </div>
        </LoadingRegion>
      )}
      {detail.isError && (
        <div className="px-page pt-5">
          <ErrorState error={detail.error} onRetry={() => detail.refetch()} />
        </div>
      )}
      {detail.data && <DayOnTheRoad book={book} today={today} detail={detail.data} />}
    </>
  )
}

function DayOnTheRoad({ book, today, detail }: { book: Book; today: string; detail: DayDetail }) {
  const navigate = useNavigate()
  const open = (itemId: string) => navigate(routes.item(book.id, today, itemId))
  const bookings = useBookings(book.id)
  const { items, legs } = detail
  const { currentId, nextId } = nowAndNext(items, clockIn(book.timezone))
  const next = items.find((i) => i.id === nextId) ?? null
  const stayId = detail.day.stay_item_id
  const stayItem = items.find((i) => i.id === stayId) ?? null
  const list = bookings.data?.items ?? []
  const allDone = items.length > 0 && currentId === items.at(-1)?.id

  return (
    <>
      <NextStop
        book={book}
        next={next}
        leg={next ? legTo(legs, items, next.id) : null}
        allDone={allDone}
        onOpen={open}
      />
      <section aria-labelledby="timeline-h" className="flex flex-col gap-3 px-page pt-6">
        <SectionHeading
          id="timeline-h"
          aside={
            <Link to={routes.route(book.id, today)} className="inline-flex min-h-target items-center font-semibold">
              {t.route}
            </Link>
          }
        >
          {t.timeline}
        </SectionHeading>
        {items.length === 0 ? (
          <p className="m-0 rounded-card border border-line bg-surface p-card text-[14px] text-ink-2">{t.empty}</p>
        ) : (
          <ol className="m-0 flex list-none flex-col rounded-card border border-line bg-surface px-4 py-0">
            {items.map((it) => (
              <TimelineRow
                key={it.id}
                as="li"
                time={it.time}
                title={it.title}
                note={it.place?.name}
                selected={it.id === currentId}
                onOpen={() => open(it.id)}
                tags={
                  it.id === currentId ? (
                    <StatusTag tone="accent">{t.now}</StatusTag>
                  ) : it.id === nextId ? (
                    <StatusTag tone="neutral">{t.next}</StatusTag>
                  ) : it.undecided ? (
                    <StatusTag tone="attention">{t.undecided}</StatusTag>
                  ) : undefined
                }
              />
            ))}
          </ol>
        )}
        <Link to={routes.day(book.id, today)} className="flex min-h-target items-center text-[14px] font-medium">
          {t.seeDay}
        </Link>
      </section>
      <TonightStay detail={detail} stayItem={stayItem} booking={stayBooking(list, stayId)} today={today} />
      {bookings.isError ? (
        <div className="px-page pt-6">
          <ErrorState error={bookings.error} onRetry={() => bookings.refetch()} />
        </div>
      ) : bookings.data ? (
        <TodayBookings bookings={todaysBookings(list, items, stayId)} items={items} />
      ) : (
        <div className="px-page pt-6">
          <Skeleton className="h-[120px] rounded-card" />
        </div>
      )}
    </>
  )
}
