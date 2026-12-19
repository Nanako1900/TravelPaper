import type { ReactNode } from 'react'
import type { PublicDay, PublicItem, PublicLeg, PublicMember, PublicPage } from '@/api/book.types'
import { Figure, MemberAvatar } from '@/components/ui'
import { copy } from '@/copy'
import { safeHttpUrl } from '@/lib/maps'
import { daysBetween, formatClock, formatDayLabel, formatItemTime } from '@/lib/time'
import { Markdown } from './Markdown'
import { anchor, daySequence } from './readerLogic'

const r = copy.book.reader

function ItemTimeCell({ item }: { item: PublicItem }) {
  const t = formatItemTime(item.time)
  return (
    <div className="w-12 flex-none pt-0.5 text-[14px] font-semibold text-ink-2 tabular">
      {t.primary}
      {t.secondary && <div className="text-label font-normal text-ink-3">{t.secondary}</div>}
    </div>
  )
}

function ItemDetails({ item }: { item: PublicItem }) {
  const maps = safeHttpUrl(item.place?.maps_url)
  const links = item.links.map((l) => ({ ...l, href: safeHttpUrl(l.url) })).filter((l) => l.href)
  const tr = item.transport
  const stayNights = item.stay ? daysBetween(item.stay.check_in_date, item.stay.check_out_date) : 0
  return (
    <>
      {tr && (
        <p className="m-0 text-[14px] text-ink-2">
          {r.ticket(tr.from, tr.to, tr.service, tr.number)}
          {(tr.depart_time || tr.arrive_time) && (
            <span className="block tabular">
              {r.ticketTimes(
                tr.depart_time && formatClock(tr.depart_time),
                tr.arrive_time && formatClock(tr.arrive_time),
              )}
            </span>
          )}
        </p>
      )}
      {stayNights > 0 && <p className="m-0 text-[14px] text-ink-2">{r.stayNights(stayNights)}</p>}
      {item.place && (
        <p className="m-0 text-[14px] text-ink-2">
          {item.place.name}
          {item.place.address && <span className="block text-ink-3">{item.place.address}</span>}
          {maps && (
            <a href={maps} target="_blank" rel="noopener noreferrer" className="block w-fit print:hidden">
              {r.mapLink}
            </a>
          )}
        </p>
      )}
      {item.note && <p className="m-0 whitespace-pre-line text-[15px] leading-7">{item.note}</p>}
      {links.length > 0 && (
        <ul className="m-0 flex list-none flex-wrap gap-x-3 p-0 text-[14px]">
          {links.map((l) => (
            <li key={l.href}>
              <a href={l.href ?? undefined} target="_blank" rel="noopener noreferrer nofollow ugc">
                {l.label}
              </a>
            </li>
          ))}
        </ul>
      )}
      <Figure
        src={item.photo?.url}
        alt={item.title ?? ''}
        source={item.photo?.source_name}
        sourceUrl={item.photo?.source_url}
      />
    </>
  )
}

function ItemEntry({ item }: { item: PublicItem }) {
  return (
    <li className="flex gap-3 break-inside-avoid">
      <ItemTimeCell item={item} />
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <h3 className="m-0 text-[16px] leading-6 font-semibold">
          {item.withheld ? r.stayWithheld : item.title}
          <span className="ml-2 text-label font-normal text-ink-3">
            {copy.itinerary.types[item.type]}
            {item.highlight && ` · ${r.highlight}`}
          </span>
        </h3>
        {!item.withheld && <ItemDetails item={item} />}
      </div>
    </li>
  )
}

function LegLine({ leg, from, to }: { leg: PublicLeg; from: 'stay' | 'item'; to: 'stay' | 'item' }) {
  const mode = copy.ui.leg.modes[leg.mode]
  const minutes = leg.minutes === null ? null : copy.ui.leg.minutes(leg.minutes)
  const end = from === 'stay' ? r.fromStay : to === 'stay' ? r.toStay : null
  return (
    <li className="ml-[60px] flex flex-col border-l-2 border-dashed border-line-strong py-1 pl-3 text-secondary text-ink-3">
      <span>{[end, r.leg(mode, minutes)].filter(Boolean).join(' · ')}</span>
      {leg.note && <span className="whitespace-pre-line">{leg.note}</span>}
    </li>
  )
}

export function PageBody({ page, level }: { page: PublicPage; level: 2 | 3 }) {
  const Heading = level === 2 ? 'h2' : 'h3'
  return (
    <section id={anchor.page(page.id)} aria-labelledby={`${anchor.page(page.id)}-t`} className="flex flex-col gap-3">
      <Heading
        id={`${anchor.page(page.id)}-t`}
        className={
          level === 2
            ? 'm-0 font-serif text-[22px] leading-8 font-bold'
            : 'm-0 font-serif text-[20px] leading-8 font-bold'
        }
      >
        {page.title}
      </Heading>
      <Markdown source={page.body_md} headingLevel={level + 1} className="text-[16px] leading-[1.85]" />
    </section>
  )
}

function Journals({ day, members, action }: { day: PublicDay; members: PublicMember[]; action?: ReactNode }) {
  if (day.journals.length === 0 && !action) return null
  const byId = new Map(members.map((m) => [m.id, m]))
  return (
    <section aria-label={r.journals} className="flex flex-col gap-3 border-t border-divider pt-4">
      <div className="flex items-baseline justify-between gap-3">
        <h3 className="m-0 font-serif text-[18px] leading-7 font-bold">{r.journals}</h3>
        {action}
      </div>
      {day.journals.length === 0 && <p className="m-0 text-secondary text-ink-3">{r.noJournal}</p>}
      <div className="grid gap-4 min-[720px]:grid-cols-2 print:grid-cols-2">
        {day.journals.map((j) => {
          const m = byId.get(j.member_id)
          const name = m?.name ?? r.untitledMember
          return (
            <article
              key={j.member_id}
              aria-label={r.journalOf(name)}
              className="flex flex-col gap-2 break-inside-avoid"
            >
              <div className="flex items-center gap-2 text-[14px] font-semibold">
                {m && <MemberAvatar member={{ ...m, claimed: true }} size="sm" />}
                {name}
              </div>
              <Markdown source={j.body_md} headingLevel={4} className="text-[15px] leading-[1.8]" />
            </article>
          )
        })}
      </div>
    </section>
  )
}

interface ReaderDayProps {
  day: PublicDay
  n: number
  members: PublicMember[]
  pages: PublicPage[]
  /** In-app only: e.g. "改" next to the day's title. */
  editLink?: ReactNode
  /** In-app only: "写我的手记". */
  journalAction?: ReactNode
}

export function ReaderDay({ day, n, members, pages, editLink, journalAction }: ReaderDayProps) {
  const id = anchor.day(day.date)
  const seq = daySequence(day)
  return (
    <section
      id={id}
      aria-labelledby={`${id}-t`}
      className="flex scroll-mt-4 flex-col gap-4 border-t border-line pt-6 print:break-before-page"
    >
      <header className="flex items-start justify-between gap-3">
        <div className="flex flex-col gap-1">
          <p className="m-0 text-label text-ink-3">{r.dayMeta(formatDayLabel(day.date), day.city)}</p>
          <h2 id={`${id}-t`} className="m-0 font-serif text-[24px] leading-8 font-bold">
            {r.dayNumber(n)}
            {day.title && <span className="block text-[18px] leading-7 font-semibold text-ink-2">{day.title}</span>}
          </h2>
        </div>
        {editLink}
      </header>
      <Figure
        src={day.photo?.url}
        alt={day.title ?? ''}
        source={day.photo?.source_name}
        sourceUrl={day.photo?.source_url}
      />
      {day.items.length === 0 ? (
        <p className="m-0 text-ink-3">{r.dayEmpty}</p>
      ) : (
        <ol className="m-0 flex list-none flex-col gap-3 p-0">
          {seq.map((e) =>
            e.kind === 'item' ? (
              <ItemEntry key={e.item.id} item={e.item} />
            ) : (
              <LegLine key={`${e.leg.from_item_id}-${e.leg.to_item_id}`} leg={e.leg} from={e.from} to={e.to} />
            ),
          )}
        </ol>
      )}
      {pages.length > 0 && (
        <div className="flex flex-col gap-4 rounded-card bg-surface p-card print:border print:border-line">
          {pages.map((p) => (
            <PageBody key={p.id} page={p} level={3} />
          ))}
        </div>
      )}
      <Journals day={day} members={members} action={journalAction} />
    </section>
  )
}
