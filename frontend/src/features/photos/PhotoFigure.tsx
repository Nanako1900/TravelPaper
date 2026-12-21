import type { Attachment } from '@/api/types'
import { PhotoCredit } from '@/components/ui'
import { AuthImage } from '@/features/attachments'
import { cn } from '@/lib/cn'

/** A 配图 with where it comes from underneath: nothing for our own, the source (linked) or 'AI 生成' otherwise. */
export function PhotoFigure({
  bookId,
  photo,
  alt,
  className,
}: {
  bookId: string
  photo: Attachment
  alt: string
  className?: string
}) {
  return (
    <figure className={cn('m-0 flex flex-col gap-1', className)}>
      <AuthImage
        bookId={bookId}
        url={photo.urls.content}
        alt={alt}
        className="aspect-[3/2] max-h-56 w-full rounded-control object-cover"
      />
      {photo.photo && photo.photo.origin !== 'own' && (
        <figcaption>
          <PhotoCredit credit={photo.photo} />
        </figcaption>
      )}
    </figure>
  )
}
