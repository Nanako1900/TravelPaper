import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { albumOriginalUrl, albumPreviewUrl } from '@/api/album'
import type { AlbumPhoto } from '@/api/album.types'
import { Button, buttonClass, CloseIcon } from '@/components/ui'
import { album, formatBytes } from '@/copy/album'
import { errorText } from '@/lib/errors'
import { formatTimestamp } from '@/lib/time'
import { fileKind } from './grouping'
import { NoPreview } from './PhotoTile'
import { canShareFiles, useSaveToPhone } from './useSaveToPhone'

const v = album.viewer

export interface ViewerNames {
  member: (id: string) => string
  /** 第2天 · 3/4 周二 · 雾川博物馆, or 未归类. */
  where: (photo: AlbumPhoto) => string
  timezone: string
}

interface Props {
  bookId: string
  photos: AlbumPhoto[]
  index: number
  names: ViewerNames
  /** I may delete this one (I uploaded it, the book is not archived). */
  canDelete: (photo: AlbumPhoto) => boolean
  readOnly: boolean
  onIndex: (index: number) => void
  onClose: () => void
  onMove: (photo: AlbumPhoto) => void
  onDelete: (photo: AlbumPhoto) => void
}

/** The 2048px preview in a box of the photo's shape (width/height are for the box only). */
function Slide({ bookId, photo, near }: { bookId: string; photo: AlbumPhoto; near: boolean }) {
  const [failed, setFailed] = useState(false)
  const ratio = photo.width && photo.height ? `${photo.width} / ${photo.height}` : '4 / 3'
  return (
    <div className="flex h-full w-full flex-none snap-center items-center justify-center px-2">
      <div className="max-h-full w-full max-w-full overflow-hidden" style={{ aspectRatio: ratio, maxHeight: '100%' }}>
        {photo.preview === 'ready' && !failed ? (
          near && (
            <img
              src={albumPreviewUrl(bookId, photo.id)}
              alt={photo.filename}
              decoding="async"
              className="h-full w-full object-contain"
              onError={() => setFailed(true)}
            />
          )
        ) : (
          <NoPreview photo={photo} large />
        )}
      </div>
    </div>
  )
}

function SaveActions({ bookId, photo }: { bookId: string; photo: AlbumPhoto }) {
  const save = useSaveToPhone(bookId, photo)
  if (!canShareFiles()) return null
  const s = save.state
  if (s.kind === 'ready')
    return (
      <Button variant="accent" onClick={() => void save.share()}>
        {v.share}
      </Button>
    )
  return (
    <>
      <Button busy={s.kind === 'loading'} onClick={() => void save.fetchIt()}>
        {s.kind === 'loading' ? v.saving(s.pct) : v.save}
      </Button>
      {s.kind === 'error' && <p className="m-0 w-full text-secondary text-attention">{errorText(s.error)}</p>}
    </>
  )
}

function Info({ props, photo }: { props: Props; photo: AlbumPhoto }) {
  const { bookId, names, readOnly } = props
  const taken = photo.taken_at ? v.taken(formatTimestamp(photo.taken_at, names.timezone)) : v.noTime
  return (
    <div className="flex flex-col gap-2 bg-surface px-page pt-3 pb-[max(12px,env(safe-area-inset-bottom))] text-ink">
      <p className="m-0 text-body font-semibold">{v.by(names.member(photo.uploaded_by_member_id))}</p>
      <p className="tabular m-0 text-secondary text-ink-2">
        {taken} · {v.where} {names.where(photo)}
      </p>
      <p className="m-0 text-label text-ink-3">
        {v.original(fileKind(photo.filename), formatBytes(photo.size))} · {photo.filename}
      </p>
      {photo.preview !== 'ready' && (
        <p className="m-0 text-secondary text-ink-3">{photo.preview === 'pending' ? v.pendingPreview : v.noPreview}</p>
      )}
      <div className="flex flex-wrap gap-2">
        <a
          href={albumOriginalUrl(bookId, photo.id)}
          download={photo.filename}
          className={buttonClass({ variant: 'secondary' })}
        >
          {v.download}
        </a>
        <SaveActions key={photo.id} bookId={bookId} photo={photo} />
        {!readOnly && <Button onClick={() => props.onMove(photo)}>{v.move}</Button>}
        {props.canDelete(photo) && (
          <Button className="text-removed" onClick={() => props.onDelete(photo)}>
            {v.delete}
          </Button>
        )}
      </div>
    </div>
  )
}

/**
 * One photo full screen, swiped sideways to the next (scroll snapping, so it
 * follows the finger natively); arrows and Escape on a keyboard. Under it:
 * who took it, when, where it belongs, and the original to download.
 */
export function PhotoViewer(props: Props) {
  const { bookId, photos, index, onIndex, onClose } = props
  const strip = useRef<HTMLDivElement>(null)
  const closeRef = useRef<HTMLButtonElement>(null)
  const photo = photos[index]

  // Open on the photo tapped (no animation); after that the strip's own scrolling moves it.
  const start = useRef(index)
  useLayoutEffect(() => {
    const el = strip.current
    if (el && el.clientWidth) el.scrollLeft = start.current * el.clientWidth
  }, [])

  useEffect(() => {
    closeRef.current?.focus()
    const html = document.documentElement
    const before = html.style.overflow
    html.style.overflow = 'hidden'
    return () => {
      html.style.overflow = before
    }
  }, [])

  const go = (i: number) => {
    if (i < 0 || i >= photos.length) return
    const el = strip.current
    if (el && el.clientWidth) el.scrollTo({ left: i * el.clientWidth })
    onIndex(i)
  }

  const keys = useRef({ index, go, onClose })
  useEffect(() => {
    keys.current = { index, go, onClose }
  })
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const k = keys.current
      if (e.key === 'Escape') k.onClose()
      if (e.key === 'ArrowLeft') k.go(k.index - 1)
      if (e.key === 'ArrowRight') k.go(k.index + 1)
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [])

  const onScroll = () => {
    const el = strip.current
    if (!el || !el.clientWidth) return
    const i = Math.round(el.scrollLeft / el.clientWidth)
    if (i !== index && i >= 0 && i < photos.length) onIndex(i)
  }

  if (!photo) return null
  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label={v.label(photo.filename)}
      className="fixed inset-0 z-50 flex flex-col bg-ink"
    >
      <div className="flex items-center justify-between px-2 pt-[max(8px,env(safe-area-inset-top))] text-white">
        <button
          ref={closeRef}
          type="button"
          onClick={onClose}
          aria-label={v.close}
          className="flex min-h-target min-w-[44px] items-center justify-center text-white"
        >
          <CloseIcon width={22} height={22} />
        </button>
        <span className="tabular text-secondary" aria-live="polite">
          {v.position(index + 1, photos.length)}
        </span>
        <span className="flex">
          <button
            type="button"
            onClick={() => go(index - 1)}
            disabled={index === 0}
            className="min-h-target px-3 text-secondary text-white disabled:opacity-40"
          >
            {v.prev}
          </button>
          <button
            type="button"
            onClick={() => go(index + 1)}
            disabled={index === photos.length - 1}
            className="min-h-target px-3 text-secondary text-white disabled:opacity-40"
          >
            {v.next}
          </button>
        </span>
      </div>
      <div
        ref={strip}
        onScroll={onScroll}
        className="flex min-h-0 flex-1 snap-x snap-mandatory overflow-x-auto overscroll-contain [scrollbar-width:none]"
      >
        {photos.map((p, i) => (
          <Slide key={p.id} bookId={bookId} photo={p} near={Math.abs(i - index) <= 1} />
        ))}
      </div>
      <Info props={props} photo={photo} />
    </div>
  )
}
