import { copy } from '@/copy'
import { cn } from '@/lib/cn'
import { safeHttpUrl } from '@/lib/maps'

/** Where a 配图 comes from (openapi PhotoSource / PublicPhoto, 0.10.0). */
export interface PhotoCreditSource {
  origin: 'own' | 'external' | 'ai_generated'
  source_name: string
  source_url: string | null
}

/**
 * The line under a 配图: nothing for a picture of our own; for one from
 * elsewhere its source, opening the source's page; for an AI picture that it
 * is AI-made, then the tool. No author or licence any more (openapi 0.10.0).
 */
export function PhotoCredit({
  credit,
  className,
}: {
  credit: PhotoCreditSource | null | undefined
  className?: string
}) {
  if (!credit || credit.origin === 'own') return null
  const t = copy.common.photoCredit
  const href = safeHttpUrl(credit.source_url)
  const name = href ? (
    <a href={href} target="_blank" rel="noopener noreferrer">
      {credit.source_name}
    </a>
  ) : (
    credit.source_name
  )
  return (
    <span className={cn('text-label text-ink-3', className)}>
      {credit.origin === 'ai_generated' && (
        <>
          <span className="font-semibold text-ink-2">{t.ai}</span>
          {t.separator}
        </>
      )}
      {t.source}
      {name}
    </span>
  )
}
