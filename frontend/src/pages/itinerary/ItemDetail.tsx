import { Link } from 'react-router'
import type { Book, Booking, Item, Leg, Member } from '@/api/types'
import { routes } from '@/app/paths'
import { AlbumEntry } from '@/features/album/AlbumEntry'
import { Button, buttonClass, Money, MoneyRange, StatusTag } from '@/components/ui'
import { copy } from '@/copy'
import { itemDetail } from '@/copy/itemDetail'
import { cn } from '@/lib/cn'
import { isCompleteMapsUrl, safeHttpUrl } from '@/lib/maps'
import { formatDayLabel, formatItemTime, todayIn } from '@/lib/time'
import { bookingFacts, bookingOf, nextLeg, placeMapUrl, stayFacts, transportFacts } from './detailFacts'
import { CopyButton, DetailSection, FactList } from './DetailParts'
import { DetailPhotos } from './DetailPhotos'
import { DetailVouchers } from './DetailVouchers'
import { ItemCandidates } from './ItemCandidates'
import { useItemVouchers, VOUCHERS_ID, type ItemVouchers } from './useItemVouchers'
import { bookingTag, undecidedTag, whoTag, type Tag } from './itemTags'

const t = itemDetail

export interface ItemDetailProps {
  book: Book
  members: Member[]
  item: Item
  dayItems: Item[]
  legs: Leg[]
  /** null while they load: no booking block until it is known. */
  bookings: Booking[] | null
  readOnly: boolean
  /** 记这一项的花费: opens 记一笔 with the item filled in. */
  onRecordExpense?: (item: Item) => void
  /** `page`: a phone page of its own (title h1, picture edge to edge); `panel`: the wide right column. */
  variant: 'page' | 'panel'
}

function headTags(item: Item, booking: Booking | undefined, props: ItemDetailProps): Tag[] {
  const { book, members, bookings } = props
  return [
    { tone: 'neutral' as const, text: copy.itinerary.types[item.type] },
    undecidedTag(item, todayIn(book.timezone)),
    item.highlight ? { tone: 'neutral' as const, text: copy.itinerary.tags.highlight } : null,
    bookings !== null ? bookingTag(item, booking, book.me, members) : null,
    whoTag(item, members),
  ].filter((x): x is Tag => x !== null)
}

function Head({ item, tags, level }: { item: Item; tags: Tag[]; level: 1 | 2 }) {
  const time = formatItemTime(item.time)
  const when = [formatDayLabel(item.date), item.time.kind === 'none' ? null : t.time(time.primary, time.secondary)]
  const H = level === 1 ? 'h1' : 'h2'
  return (
    <header className="flex flex-col gap-1.5">
      <div className="flex flex-wrap gap-1.5">
        {tags.map((tag) => (
          <StatusTag key={tag.text} tone={tag.tone}>
            {tag.text}
          </StatusTag>
        ))}
      </div>
      <H className="m-0 text-title font-bold">{item.title}</H>
      <p className="tabular m-0 text-body text-ink-2">{when.filter(Boolean).join(' · ')}</p>
    </header>
  )
}

/** 在地图中打开 and 看凭证: what someone on the way needs first. */
function Actions({ item, vouchers }: { item: Item; vouchers: ItemVouchers }) {
  const map = placeMapUrl(item)
  const files = vouchers.list.items
  if (!map && files.length === 0) return null
  const showVouchers = () => {
    const [only] = files
    if (files.length === 1 && only) return vouchers.viewer.open(only)
    document.getElementById(VOUCHERS_ID)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  }
  return (
    <div className="flex flex-wrap gap-2">
      {map && (
        <a
          href={map}
          target="_blank"
          rel="noopener noreferrer"
          className={buttonClass({ variant: 'accent', pill: true })}
        >
          {t.place.openMap}
        </a>
      )}
      {files.length > 0 && (
        <Button pill variant={map ? 'secondary' : 'accent'} onClick={showVouchers}>
          {files.length > 1 ? t.vouchers.showCount(files.length) : t.vouchers.show}
        </Button>
      )}
    </div>
  )
}

function PlaceBlock({ item, level }: { item: Item; level: 2 | 3 }) {
  const place = item.place
  if (!place) return null
  const address = place.address?.trim()
  return (
    <DetailSection title={t.place.heading} level={level}>
      <div className="flex flex-col gap-0.5">
        <span className="text-body font-semibold">{place.name}</span>
        {address && (
          <span className="flex flex-wrap items-baseline gap-x-3">
            <span className="text-body text-ink-2 select-text">{address}</span>
            <CopyButton text={address} label={t.place.copyAddress} />
          </span>
        )}
      </div>
    </DetailSection>
  )
}

function BookingBlock(props: { booking: Booking; level: 2 | 3; book: Book; members: Member[] }) {
  const { booking, level, book, members } = props
  return (
    <DetailSection title={t.booking.heading} level={level}>
      <FactList facts={bookingFacts(booking, book.me, members, book)} />
      {booking.note && <p className="m-0 text-secondary whitespace-pre-line text-ink-2">{booking.note}</p>}
      <Link to={routes.bookings(book.id)} className="flex min-h-target w-fit items-center text-[14px] font-medium">
        {t.booking.toList}
      </Link>
    </DetailSection>
  )
}

function NextLegLine({ props, level }: { props: ItemDetailProps; level: 2 | 3 }) {
  const next = nextLeg(props.item, props.dayItems, props.legs)
  if (!next) return null
  const { leg } = next
  const url = safeHttpUrl(leg.maps_url)
  const parts = [copy.ui.leg.modes[leg.mode], leg.minutes !== null ? copy.ui.leg.minutes(leg.minutes) : null].filter(
    Boolean,
  )
  return (
    <DetailSection title={t.more.next} level={level}>
      <div className="flex items-start justify-between gap-3 rounded-control border border-dashed border-line-strong px-3 py-2">
        <div className="flex min-w-0 flex-col gap-0.5">
          <span className="text-body font-medium">{t.more.nextTo(next.to)}</span>
          <span className="text-secondary text-ink-2">
            {parts.join(' · ')}
            {leg.cost && (
              <>
                {' · '}
                <Money value={leg.cost} book={props.book} />
                {leg.cost_per_person && ` ${copy.ui.leg.perPerson}`}
              </>
            )}
          </span>
          {leg.note && <span className="text-label whitespace-pre-line text-ink-3">{leg.note}</span>}
        </div>
        {url && isCompleteMapsUrl(url, true) && (
          <a
            href={url}
            target="_blank"
            rel="noopener noreferrer"
            className="flex min-h-target flex-none items-center text-secondary font-semibold"
          >
            {copy.ui.leg.view}
          </a>
        )}
      </div>
    </DetailSection>
  )
}

function MoreBlocks({ props, level }: { props: ItemDetailProps; level: 2 | 3 }) {
  const { item, book } = props
  const links = item.links.flatMap((l) => {
    const url = safeHttpUrl(l.url)
    return url ? [{ label: l.label.trim() || url, url }] : []
  })
  return (
    <>
      {item.note?.trim() && (
        <DetailSection title={t.more.note} level={level}>
          <p className="m-0 text-body whitespace-pre-line break-words select-text">{item.note.trim()}</p>
        </DetailSection>
      )}
      {links.length > 0 && (
        <DetailSection title={t.more.links} level={level}>
          <ul className="m-0 flex list-none flex-col p-0">
            {links.map((l) => (
              <li key={l.url}>
                <a
                  href={l.url}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="flex min-h-target items-center break-all"
                >
                  {l.label}
                </a>
              </li>
            ))}
          </ul>
        </DetailSection>
      )}
      {item.estimate && (
        <DetailSection title={t.more.estimate} level={level}>
          <p className="m-0 text-body">
            <MoneyRange value={item.estimate} book={book} />
            {item.estimate_per_person && ` ${t.more.perPerson}`}
          </p>
        </DetailSection>
      )}
    </>
  )
}

/**
 * One item of the itinerary, to read on the way (README "Item detail"):
 * its pictures, what and when, the way to open it on a map and its vouchers,
 * then by type the stay or the train, the booking, the note, links, the
 * estimate and the way on to the next stop. Only what is there is drawn, so an
 * item the AI has only half filled in still reads as a whole.
 */
export function ItemDetail(props: ItemDetailProps) {
  const { book, members, item, bookings, readOnly, onRecordExpense, variant } = props
  const booking = bookings ? bookingOf(item, bookings) : undefined
  const vouchers = useItemVouchers(book.id, item, booking)
  const level = variant === 'page' ? 2 : 3
  const stay = stayFacts(item.stay)
  const transport = transportFacts(item.transport, book)
  return (
    <article aria-label={t.label(item.title)} className="flex flex-col gap-4">
      <DetailPhotos
        bookId={book.id}
        item={item}
        edgeToEdge={variant === 'page'}
        className={cn(variant === 'panel' && 'overflow-hidden rounded-control')}
      />
      <div className={cn('flex flex-col gap-5', variant === 'page' && 'px-page')}>
        <Head item={item} tags={headTags(item, booking, props)} level={variant === 'page' ? 1 : 2} />
        <ItemCandidates book={book} members={members} item={item} readOnly={readOnly} level={level} />
        <Actions item={item} vouchers={vouchers} />
        <PlaceBlock item={item} level={level} />
        {stay.length > 0 && (
          <DetailSection title={t.stay.heading} level={level}>
            <FactList facts={stay} />
          </DetailSection>
        )}
        {item.transport && (
          <DetailSection title={t.transport.heading} level={level}>
            <p className="m-0 text-body font-semibold">{t.transport.route(item.transport.from, item.transport.to)}</p>
            <FactList facts={transport} />
          </DetailSection>
        )}
        {booking && <BookingBlock booking={booking} level={level} book={book} members={members} />}
        <DetailVouchers bookId={book.id} vouchers={vouchers} readOnly={readOnly} level={level} />
        <AlbumEntry bookId={book.id} date={item.date} itemId={item.id} readOnly={readOnly} />
        <MoreBlocks props={props} level={level} />
        <NextLegLine props={props} level={level} />
        {!readOnly && onRecordExpense && (
          <Button variant="accent-outline" className="self-start" onClick={() => onRecordExpense(item)}>
            {copy.ledger.entry.fromItem}
          </Button>
        )}
      </div>
    </article>
  )
}
