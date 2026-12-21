import { useContext } from 'react'
import type { ReaderPhoto } from '@/api/book.types'
import { Figure } from '@/components/ui'
import { ReaderImageContext } from './readerImage'

/**
 * A 配图 in the reading view, with its source underneath when it is not our
 * own. Nothing when there is none: the public page never gets pictures from
 * elsewhere or AI pictures, so no empty box is left for them.
 */
export function ReaderFigure({ photo, alt }: { photo: ReaderPhoto | null | undefined; alt: string }) {
  const render = useContext(ReaderImageContext)
  return (
    <Figure src={photo?.url} alt={alt} credit={photo} image={render && photo ? render(photo.url, alt) : undefined} />
  )
}
