import { useEffect } from 'react'
import { useAttachmentFile } from '@/api/attachments'
import { holdObjectUrl, objectUrlFor } from './objectUrls'

/**
 * An attachment's picture (`urls.thumb` or `urls.content`) as an object URL,
 * read with the session like `AuthImage`, for a component that draws its own
 * `<img>`. `null` while loading, when it failed, or with no `url`.
 */
export function useImageSrc(bookId: string, url: string | null): string | null {
  const blob = useAttachmentFile(bookId, url).data
  useEffect(() => (blob ? holdObjectUrl(blob) : undefined), [blob])
  return blob ? objectUrlFor(blob) : null
}
