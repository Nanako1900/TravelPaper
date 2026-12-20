import { useContext } from 'react'
import type { PublicPhoto } from '@/api/book.types'
import { Figure } from '@/components/ui'
import { copy } from '@/copy'
import { ReaderImageContext } from './readerImage'

/** 作者 and 许可 (openapi PublicPhoto 0.7.0); a picture of my own may have no licence. */
function readerCredits(photo: PublicPhoto): string[] {
  const out = [copy.photos.credit.author(photo.author)]
  if (photo.license) out.push(copy.photos.credit.license(photo.license))
  return out
}

/** A 配图 in the reading view, with its source underneath. Nothing when there is none. */
export function ReaderFigure({ photo, alt }: { photo: PublicPhoto | null | undefined; alt: string }) {
  const render = useContext(ReaderImageContext)
  return (
    <Figure
      src={photo?.url}
      alt={alt}
      source={photo?.source_name}
      sourceUrl={photo?.source_url}
      credits={photo ? readerCredits(photo) : []}
      image={render && photo ? render(photo.url, alt) : undefined}
    />
  )
}
