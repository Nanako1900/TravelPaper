import { useState } from 'react'
import { useAttachmentsById } from '@/api/attachments'
import type { Item } from '@/api/types'
import { Skeleton } from '@/components/ui'
import { copy } from '@/copy'
import { itemDetail } from '@/copy/itemDetail'
import { AuthImage, useOpenAttachment } from '@/features/attachments'
import { cn } from '@/lib/cn'
import { errorCode } from '@/lib/errors'
import { safeHttpUrl } from '@/lib/maps'
import { orderedPhotoIds } from './detailFacts'

const t = itemDetail.photos

/**
 * The item's 配图 at the top of its detail: one large picture, swiped
 * sideways when there are several (scroll snapping, no script), each opening
 * full screen with zoom. Draws nothing without pictures, so the detail starts
 * with its title instead of an empty box. The credit of the picture in view
 * is under it (product design §8.6).
 */
export function DetailPhotos({
  bookId,
  item,
  className,
  edgeToEdge = false,
}: {
  bookId: string
  item: Item
  className?: string
  /** On the phone page the picture spans the screen: its credit then keeps the page margin. */
  edgeToEdge?: boolean
}) {
  const ids = orderedPhotoIds(item)
  const { entries } = useAttachmentsById(bookId, ids)
  const viewer = useOpenAttachment(bookId)
  const [index, setIndex] = useState(0)
  // A picture deleted meanwhile (404) is left out; one still loading keeps its box.
  const shown = entries.filter(({ query }) => !(query.isError && errorCode(query.error) === 'not_found'))
  if (shown.length === 0) return null
  const current = shown[Math.min(index, shown.length - 1)]?.query.data
  const credit = current?.photo
  const sourceUrl = safeHttpUrl(credit?.source_url)
  const alt = copy.photos.itemAlt(item.title)

  return (
    <section aria-label={copy.photos.heading} className={cn('flex flex-col gap-1.5', className)}>
      <div className="relative">
        <ul
          className="m-0 flex list-none snap-x snap-mandatory overflow-x-auto overscroll-x-contain p-0 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
          onScroll={(e) => {
            const el = e.currentTarget
            setIndex(Math.round(el.scrollLeft / Math.max(1, el.clientWidth)))
          }}
        >
          {shown.map(({ id, query }, i) => (
            <li key={id} className="w-full flex-none snap-center">
              {query.data ? (
                <button
                  type="button"
                  className="block w-full p-0"
                  aria-label={t.open(i + 1, shown.length)}
                  onClick={() => query.data && viewer.open(query.data)}
                >
                  <AuthImage
                    bookId={bookId}
                    url={query.data.urls.content}
                    alt={shown.length > 1 ? copy.photos.nth(alt, i + 1) : alt}
                    className="aspect-[4/3] w-full bg-muted object-cover"
                  />
                </button>
              ) : (
                <Skeleton className="aspect-[4/3] w-full" />
              )}
            </li>
          ))}
        </ul>
        {shown.length > 1 && (
          <span className="tabular pointer-events-none absolute right-3 bottom-3 rounded-pill bg-ink/60 px-2 py-0.5 text-label text-white">
            {t.count(Math.min(index, shown.length - 1) + 1, shown.length)}
          </span>
        )}
      </div>
      {credit && (
        <p className={cn('m-0 flex flex-wrap gap-x-2 text-label text-ink-3', edgeToEdge && 'px-page')}>
          <span>{copy.photos.origin[credit.origin]}</span>
          <span>
            {sourceUrl ? (
              <a href={sourceUrl} target="_blank" rel="noopener noreferrer">
                {copy.photos.credit.source(credit.source_name)}
              </a>
            ) : (
              copy.photos.credit.source(credit.source_name)
            )}
          </span>
          {credit.author && <span>{copy.photos.credit.author(credit.author)}</span>}
          {credit.license && <span>{copy.photos.credit.license(credit.license)}</span>}
        </p>
      )}
      {viewer.element}
    </section>
  )
}
