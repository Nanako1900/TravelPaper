import { copy } from '@/copy'
import { cn } from '@/lib/cn'

interface FigureProps {
  src: string | null | undefined
  alt: string
  /** Where the picture comes from — always shown (product design §8.6). */
  source: string | null | undefined
  sourceUrl?: string | null
  className?: string
}

/** Picture with a one-line source under it. With no picture it renders nothing — no empty slot (ui.md §6 配图). */
export function Figure({ src, alt, source, sourceUrl, className }: FigureProps) {
  if (!src) return null
  return (
    <figure className={cn('m-0 flex flex-col gap-1', className)}>
      <img src={src} alt={alt} loading="lazy" className="w-full rounded-control object-cover" />
      {source && (
        <figcaption className="text-label text-ink-3">
          {copy.common.sourcePrefix}
          {sourceUrl ? (
            <a href={sourceUrl} target="_blank" rel="noopener noreferrer">
              {source}
            </a>
          ) : (
            source
          )}
        </figcaption>
      )}
    </figure>
  )
}
