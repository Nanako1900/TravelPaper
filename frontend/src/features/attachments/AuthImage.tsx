import { useEffect } from 'react'
import { useAttachmentFile } from '@/api/attachments'
import { Skeleton } from '@/components/ui'
import { copy } from '@/copy'
import { cn } from '@/lib/cn'
import { holdObjectUrl, objectUrlFor } from './objectUrls'

interface Props {
  bookId: string
  /** An attachment's `urls.thumb` or `urls.content`: read with the session, never a public address. */
  url: string
  alt: string
  className?: string
  /** Shown while loading; defaults to a grey block of the image's box. */
  skeletonClassName?: string
}

/**
 * A picture read through the authenticated `/thumb` or `/content` endpoint and
 * shown from a blob. Give it a box that does not depend on the picture (a fixed
 * height or aspect ratio): the grey block while loading takes the same box,
 * and the picture fades in over it, so nothing around it moves.
 */
export function AuthImage({ bookId, url, alt, className, skeletonClassName }: Props) {
  const file = useAttachmentFile(bookId, url)
  const blob = file.data
  useEffect(() => (blob ? holdObjectUrl(blob) : undefined), [blob])
  if (file.isPending) return <Skeleton className={cn(className, skeletonClassName)} />
  if (file.isError || !blob)
    return (
      <span className={cn('flex items-center justify-center bg-muted p-2 text-label text-ink-3', className)}>
        {copy.attachments.thumbFailed}
      </span>
    )
  return (
    <img
      src={objectUrlFor(blob)}
      alt={alt}
      className={cn('motion-safe:animate-[tp-fade-in_200ms_ease-out]', className)}
    />
  )
}
