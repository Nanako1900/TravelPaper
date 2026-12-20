import { useEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import type { Attachment } from '@/api/types'
import { Button, CloseIcon } from '@/components/ui'
import { copy } from '@/copy'
import { AuthImage } from './AuthImage'

const t = copy.attachments.viewer
const ZOOMS = [1, 2, 3] as const

interface Props {
  bookId: string
  attachment: Attachment
  onClose: () => void
}

/**
 * An image full screen, read through `/content`. 放大 / 缩小 step the zoom and
 * the picture scrolls inside the frame; pinch-zoom still works on phones.
 */
export function AttachmentViewer({ bookId, attachment, onClose }: Props) {
  const [zoom, setZoom] = useState<(typeof ZOOMS)[number]>(1)
  const closeRef = useRef<HTMLButtonElement>(null)
  const onCloseRef = useRef(onClose)
  useEffect(() => {
    onCloseRef.current = onClose
  })
  useEffect(() => {
    const opener = document.activeElement as HTMLElement | null
    closeRef.current?.focus()
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return
      e.preventDefault()
      e.stopPropagation()
      onCloseRef.current()
    }
    document.addEventListener('keydown', onKey, true)
    return () => {
      document.removeEventListener('keydown', onKey, true)
      opener?.focus()
    }
  }, [])
  const i = ZOOMS.indexOf(zoom)
  return createPortal(
    <div
      role="dialog"
      aria-modal="true"
      aria-label={t.title}
      className="fixed inset-0 z-50 flex flex-col bg-ink pt-[env(safe-area-inset-top)] pr-[env(safe-area-inset-right)] pb-[env(safe-area-inset-bottom)] pl-[env(safe-area-inset-left)]"
    >
      <div className="flex items-center justify-between gap-2 px-3 py-2 text-white">
        <span className="min-w-0 truncate text-secondary">{attachment.filename}</span>
        <button
          ref={closeRef}
          type="button"
          aria-label={copy.common.close}
          onClick={onClose}
          className="flex min-h-target min-w-target items-center justify-center rounded-control text-white"
        >
          <CloseIcon width={22} height={22} />
        </button>
      </div>
      <div className="min-h-0 flex-1 overflow-auto">
        <div className="flex min-h-full items-center justify-center" style={{ width: `${zoom * 100}%` }}>
          <AuthImage
            bookId={bookId}
            url={attachment.urls.content}
            alt={attachment.filename}
            className="h-auto w-full object-contain"
            skeletonClassName="h-64"
          />
        </div>
      </div>
      <div className="flex items-center justify-center gap-2 px-3 py-3">
        <Button disabled={i === 0} onClick={() => setZoom(ZOOMS[i - 1] ?? 1)}>
          {t.zoomOut}
        </Button>
        <span className="min-w-12 text-center text-secondary text-white tabular" aria-live="polite">
          {t.zoomLevel(zoom)}
        </span>
        <Button disabled={i === ZOOMS.length - 1} onClick={() => setZoom(ZOOMS[i + 1] ?? 3)}>
          {t.zoomIn}
        </Button>
        {zoom !== 1 && (
          <Button variant="link" className="text-white" onClick={() => setZoom(1)}>
            {t.reset}
          </Button>
        )}
      </div>
    </div>,
    document.body,
  )
}
