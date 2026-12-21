import type { ReactNode } from 'react'
import { cn } from '@/lib/cn'
import { PhotoCredit, type PhotoCreditSource } from './PhotoCredit'

interface FigureProps {
  src: string | null | undefined
  alt: string
  /** Where the picture comes from; nothing is written under a picture of our own. */
  credit?: PhotoCreditSource | null
  className?: string
  /** Draws the picture instead of a plain `<img src>`, e.g. one read with the session. */
  image?: ReactNode
}

/** Picture with its source under it, if any. With no picture it renders nothing — no empty slot (ui.md §6 配图). */
export function Figure({ src, alt, credit, className, image }: FigureProps) {
  if (!src) return null
  const caption = credit && credit.origin !== 'own'
  return (
    <figure className={cn('m-0 flex flex-col gap-1', className)}>
      {image ?? <img src={src} alt={alt} loading="lazy" className="aspect-[3/2] w-full rounded-control object-cover" />}
      {caption && (
        <figcaption>
          <PhotoCredit credit={credit} />
        </figcaption>
      )}
    </figure>
  )
}
