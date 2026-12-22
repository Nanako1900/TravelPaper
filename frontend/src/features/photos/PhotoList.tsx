import type { Attachment } from '@/api/types'
import { Button, StatusTag } from '@/components/ui'
import { copy } from '@/copy'
import { AuthImage } from '@/features/attachments'
import { cn } from '@/lib/cn'

const t = copy.photos

interface PhotoStripProps {
  photos: Attachment[]
  shownId: string | null
  alt: string
  onShow: (p: Attachment) => void
}

/** Several pictures, small, in one row; a tap shows that one large. */
export function PhotoStrip({ photos, shownId, alt, onShow }: PhotoStripProps) {
  return (
    <ul aria-label={t.all(photos.length)} className="m-0 flex list-none gap-2 overflow-x-auto p-0.5 pb-2">
      {photos.map((p, i) => (
        <li key={p.id} className="flex-none">
          <button
            type="button"
            aria-pressed={p.id === shownId}
            onClick={() => onShow(p)}
            className={cn(
              'block cursor-pointer rounded-control border-0 bg-transparent p-0',
              p.id === shownId && 'ring-2 ring-accent',
            )}
          >
            <AuthImage
              bookId={p.book_id}
              url={p.urls.thumb}
              alt={t.nth(alt, i + 1)}
              className="block size-14 rounded-control object-cover"
            />
          </button>
        </li>
      ))}
    </ul>
  )
}

interface PhotoListProps {
  photos: Attachment[]
  mainId: string | null
  alt: string
  busy: boolean
  onPrimary: (p: Attachment) => void
  onRemove: (p: Attachment) => void
}

/** Every picture of the target, one per row: which is the main one, and what can be done with each. */
export function PhotoList({ photos, mainId, alt, busy, onPrimary, onRemove }: PhotoListProps) {
  return (
    <ul
      aria-label={t.all(photos.length)}
      className="m-0 flex list-none flex-col divide-y divide-line rounded-control border border-line bg-surface p-0"
    >
      {photos.map((p, i) => (
        <li key={p.id} className="flex items-center gap-3 px-3 py-2">
          <AuthImage
            bookId={p.book_id}
            url={p.urls.thumb}
            alt={t.nth(alt, i + 1)}
            className="size-14 flex-none rounded-control object-cover"
          />
          <div className="flex flex-1 items-center">
            {p.id === mainId ? (
              <StatusTag tone="accent">{t.primary}</StatusTag>
            ) : (
              <Button
                variant="link"
                aria-label={t.makePrimaryNamed(i + 1)}
                disabled={busy}
                onClick={() => onPrimary(p)}
              >
                {t.makePrimary}
              </Button>
            )}
          </div>
          <Button
            variant="link"
            className="flex-none text-removed"
            aria-label={t.removeNamed(i + 1)}
            disabled={busy}
            onClick={() => onRemove(p)}
          >
            {t.removeShort}
          </Button>
        </li>
      ))}
    </ul>
  )
}
