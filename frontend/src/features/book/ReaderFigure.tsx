import { useContext } from 'react'
import type { PublicPhoto } from '@/api/book.types'
import { Figure } from '@/components/ui'
import { ReaderImageContext } from './readerImage'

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
