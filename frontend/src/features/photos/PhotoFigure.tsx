import type { ReactNode } from 'react'
import type { Attachment } from '@/api/types'
import { PhotoCredit } from '@/components/ui'
import { AuthImage } from '@/features/attachments'
import { cn } from '@/lib/cn'

/** A 配图 with where it comes from underneath: nothing for our own, the source (linked) or 'AI 生成' otherwise. */
export function PhotoFigure({
  bookId,
  photo,
  alt,
  action,
  className,
}: {
  bookId: string
  photo: Attachment
  alt: string
  /** At the end of the credit's line. */
  action?: ReactNode
  className?: string
}) {
  const credited = photo.photo != null && photo.photo.origin !== 'own'
  return (
    <figure className={cn('m-0 flex flex-col gap-1', className)}>
      <AuthImage
        bookId={bookId}
        url={photo.urls.content}
        alt={alt}
        className="aspect-[3/2] max-h-56 w-full rounded-control object-cover"
      />
      {(credited || action) && (
        <div className="flex items-center justify-between gap-3">
          {credited ? (
            <figcaption className="min-w-0">
              <PhotoCredit credit={photo.photo} />
            </figcaption>
          ) : (
            <span />
          )}
          {action}
        </div>
      )}
    </figure>
  )
}
