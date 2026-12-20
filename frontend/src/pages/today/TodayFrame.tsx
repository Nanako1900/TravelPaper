import { lazy, Suspense, useState, type ReactNode } from 'react'
import type { Book, Member } from '@/api/types'
import { copy } from '@/copy'
import { hasCover, smallGlassPill } from './hero'
import { HeroBackdrop } from './HeroBackdrop'
import { TodayHeader } from './TodayHeader'
import { CoverPlaceholder } from './TodaySkeleton'

// The picture, its sheet and the 加封面 link load after the page itself (they pull in the attachment code).
const loadPhotos = () => import('@/features/photos')
const CoverImage = lazy(() => loadPhotos().then((m) => ({ default: m.CoverImage })))
const CoverSheet = lazy(() => loadPhotos().then((m) => ({ default: m.CoverSheet })))
const BookCover = lazy(() => loadPhotos().then((m) => ({ default: m.BookCover })))

interface Props {
  book: Book
  members: Member[]
  children: ReactNode
}

/**
 * 今天's frame: the header, and the book's cover as its background when there
 * is one — sharp under the header, blurring and fading into the page where the
 * day's headline starts. All there is to do with the cover (its credit, every
 * picture, 设为主图, 删掉, 再加一张) sits in a sheet behind one quiet 换封面 pill.
 * With no cover: the plain header and the 加封面 link, no empty band.
 */
export function TodayFrame({ book, members, children }: Props) {
  const [sheetOpen, setSheetOpen] = useState(false)
  const cover = hasCover(book)
  return (
    <div className="tp-today relative isolate flex flex-col">
      {cover ? (
        <>
          <HeroBackdrop>
            <Suspense fallback={null}>
              <CoverImage book={book} className="tp-hero__img" />
            </Suspense>
          </HeroBackdrop>
          <div className="tp-hero-top flex flex-col">
            <TodayHeader book={book} members={members} onImage />
            <div className="mt-auto flex justify-end px-page pb-2.5">
              <button
                type="button"
                onPointerDown={() => void loadPhotos()}
                onClick={() => setSheetOpen(true)}
                className="inline-flex min-h-target items-center print:hidden"
              >
                <span className={smallGlassPill}>
                  {book.archived ? copy.photos.coverAbout : copy.photos.coverManage}
                </span>
              </button>
            </div>
          </div>
        </>
      ) : (
        <>
          <TodayHeader book={book} members={members} />
          <Suspense fallback={<CoverPlaceholder book={book} />}>
            <BookCover book={book} className="px-page pt-3" />
          </Suspense>
        </>
      )}
      {children}
      {sheetOpen && (
        <Suspense fallback={null}>
          <CoverSheet book={book} onClose={() => setSheetOpen(false)} />
        </Suspense>
      )}
    </div>
  )
}
