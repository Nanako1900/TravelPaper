import type { Attachment } from '@/api/types'
import { copy } from '@/copy'
import { AuthImage } from '@/features/attachments'
import { cn } from '@/lib/cn'

const t = copy.photos

/** A 配图 with its credit underneath: what kind of picture, its source (linked), author and licence (§8.6). */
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
  const credit = photo.photo
  const safeUrl = credit?.source_url && /^https?:\/\//i.test(credit.source_url) ? credit.source_url : null
  return (
    <figure className={cn('m-0 flex flex-col gap-1', className)}>
      <AuthImage
        bookId={bookId}
        url={photo.urls.content}
        alt={alt}
        className="max-h-56 w-full rounded-control object-cover"
        skeletonClassName="h-40"
      />
      {credit && (
        <figcaption className="flex flex-wrap gap-x-2 text-label text-ink-3">
          <span>{t.origin[credit.origin]}</span>
          <span>
            {safeUrl ? (
              <a href={safeUrl} target="_blank" rel="noopener noreferrer">
                {t.credit.source(credit.source_name)}
              </a>
            ) : (
              t.credit.source(credit.source_name)
            )}
          </span>
          {credit.author && <span>{t.credit.author(credit.author)}</span>}
          {credit.license && <span>{t.credit.license(credit.license)}</span>}
        </figcaption>
      )}
    </figure>
  )
}
