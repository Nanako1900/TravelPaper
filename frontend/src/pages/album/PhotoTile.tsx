import { useState } from 'react'
import { albumThumbUrl } from '@/api/album'
import type { AlbumPhoto } from '@/api/album.types'
import { album } from '@/copy/album'
import { cn } from '@/lib/cn'
import { fileKind } from './grouping'

/**
 * What stands in for a picture that has none (yet): the file's kind and name,
 * and whether its preview is on the way or will never come (RAW).
 */
export function NoPreview({ photo, large = false }: { photo: AlbumPhoto; large?: boolean }) {
  return (
    <span
      className={cn(
        'flex h-full w-full flex-col items-center justify-center gap-1 overflow-hidden bg-muted p-1.5 text-center',
        large ? 'text-body text-ink-2' : 'text-label text-ink-3',
      )}
    >
      <span className={cn('rounded-tag border border-line-strong bg-surface px-1.5 font-semibold text-ink-2')}>
        {album.tile.kind(fileKind(photo.filename))}
      </span>
      <span className="line-clamp-2 break-all">{photo.filename}</span>
      <span>{photo.preview === 'pending' ? album.tile.pending : album.tile.none}</span>
    </span>
  )
}

/** The small picture (the 400px preview), loaded when it scrolls near; a grey box until then. */
export function Thumb({ bookId, photo }: { bookId: string; photo: AlbumPhoto }) {
  const [failed, setFailed] = useState(false)
  if (photo.preview !== 'ready' || failed) return <NoPreview photo={photo} />
  return (
    <img
      src={albumThumbUrl(bookId, photo.id)}
      alt=""
      loading="lazy"
      decoding="async"
      className="h-full w-full object-cover motion-safe:animate-[tp-fade-in_200ms_ease-out]"
      onError={() => setFailed(true)}
    />
  )
}

interface TileProps {
  bookId: string
  photo: AlbumPhoto
  selecting: boolean
  selected: boolean
  onOpen: (photo: AlbumPhoto) => void
  onToggle: (photo: AlbumPhoto) => void
}

/** A square in the wall: opens the photo, or in 选择 picks it (a check mark, not only a colour). */
export function PhotoTile({ bookId, photo, selecting, selected, onOpen, onToggle }: TileProps) {
  const label = selecting ? album.tile.select(photo.filename) : album.tile.open(photo.filename)
  return (
    <li className="relative aspect-square overflow-hidden bg-muted">
      <button
        type="button"
        aria-label={label}
        aria-pressed={selecting ? selected : undefined}
        onClick={() => (selecting ? onToggle(photo) : onOpen(photo))}
        className="block h-full w-full focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent"
      >
        <Thumb bookId={bookId} photo={photo} />
        {selecting && (
          <span
            aria-hidden="true"
            className={cn(
              'absolute right-1.5 top-1.5 flex h-6 w-6 items-center justify-center rounded-pill border-2 text-[13px] font-bold',
              selected ? 'border-white bg-accent text-white' : 'border-white bg-ink/30 text-transparent',
            )}
          >
            ✓
          </span>
        )}
        {selecting && selected && <span aria-hidden="true" className="absolute inset-0 border-4 border-accent" />}
      </button>
    </li>
  )
}
