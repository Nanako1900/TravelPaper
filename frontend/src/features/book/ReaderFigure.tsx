import { createContext, useContext, type ReactNode } from 'react'
import type { PublicPhoto } from '@/api/book.types'
import { Figure } from '@/components/ui'

/**
 * How the reader draws a picture. The public page uses plain addresses under
 * its token; the in-app 旅书 provides a renderer that reads attachments with
 * the session (no guessable public address, architecture.md §7).
 */
export const ReaderImageContext = createContext<((url: string, alt: string) => ReactNode) | null>(null)

/** A 配图 in the reading view, with its source underneath. Nothing when there is none. */
export function ReaderFigure({ photo, alt }: { photo: PublicPhoto | null | undefined; alt: string }) {
  const render = useContext(ReaderImageContext)
  return (
    <Figure
      src={photo?.url}
      alt={alt}
      source={photo?.source_name}
      sourceUrl={photo?.source_url}
      image={render && photo ? render(photo.url, alt) : undefined}
    />
  )
}
