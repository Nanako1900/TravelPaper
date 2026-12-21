import { useEffect, useId, useState, type RefObject } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { deleteAlbumPhoto } from '@/api/album'
import type { AlbumPhoto } from '@/api/album.types'
import { keys } from '@/api/keys'
import { Button, buttonClass, Card } from '@/components/ui'
import { album, formatBytes } from '@/copy/album'
import { albumUploads } from '@/features/album/albumUploads'
import { isActive, isFinished } from '@/features/album/uploadQueue'
import type { UploadItem } from '@/features/album/uploadTypes'
import { cn } from '@/lib/cn'
import { errorText } from '@/lib/errors'
import { uploadStatusText } from './uploadText'

const q = album.queue

interface PickerProps {
  onFiles: (files: File[]) => void
  libraryRef?: RefObject<HTMLLabelElement | null>
}

/**
 * 从相册选 and 拍照. `accept="image/*"` and nothing narrower: on iOS a list of
 * exact types makes Safari convert the photo to the first type listed (HEIC
 * → JPEG), while the bare wildcard hands over the original file (README
 * "图册"; to be checked on a real phone). Every picked file goes as it is.
 */
function Pickers({ onFiles, libraryRef }: PickerProps) {
  const lib = useId()
  const cam = useId()
  const pick = (e: React.ChangeEvent<HTMLInputElement>) => {
    onFiles(Array.from(e.target.files ?? []))
    e.target.value = ''
  }
  const label = (variant: 'primary' | 'secondary') =>
    cn(
      buttonClass({ variant }),
      'cursor-pointer focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-accent',
    )
  return (
    <div className="flex flex-wrap gap-2">
      <label ref={libraryRef} htmlFor={lib} className={label('primary')}>
        {album.upload.fromLibrary}
        <input id={lib} type="file" accept="image/*" multiple className="sr-only" onChange={pick} />
      </label>
      <label htmlFor={cam} className={label('secondary')}>
        {album.upload.camera}
        <input id={cam} type="file" accept="image/*" capture="environment" className="sr-only" onChange={pick} />
      </label>
    </div>
  )
}

/** A clock for "N 秒后再试", ticking only while something waits. */
function useNow(active: boolean): number {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    if (!active) return
    const t = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(t)
  }, [active])
  return active ? now : 0
}

function QueueRow({ item, now }: { item: UploadItem; now: number }) {
  const queue = albumUploads()
  const pct = item.size > 0 ? Math.round((item.loaded / item.size) * 100) : 0
  const failed = item.status === 'failed'
  return (
    <li className="flex flex-col gap-1 border-t border-divider py-2 first:border-t-0">
      <div className="flex items-center justify-between gap-2">
        <span className="min-w-0 truncate text-body">{item.name}</span>
        <span className="flex-none text-label text-ink-3">{formatBytes(item.size)}</span>
      </div>
      {item.status === 'uploading' && (
        <div
          role="progressbar"
          aria-label={item.name}
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={pct}
          className="h-1 overflow-hidden rounded-pill bg-muted"
        >
          <div className="h-full bg-accent transition-[width]" style={{ width: `${pct}%` }} />
        </div>
      )}
      <div className="flex flex-wrap items-center justify-between gap-x-3">
        <span className={cn('text-secondary', failed ? 'text-attention' : 'text-ink-3')}>
          {failed && '! '}
          {uploadStatusText(item, now)}
          {item.status === 'needsFile' && ` · ${q.pickAgain}`}
        </span>
        <span className="flex gap-3">
          {failed && item.retryable && item.file && (
            <Button variant="link" onClick={() => queue.retry(item.key)}>
              {q.retry}
            </Button>
          )}
          {!isFinished(item) && (
            <Button variant="link" onClick={() => void queue.remove(item.key)}>
              {item.photo && item.status !== 'failed' ? q.giveUp : q.remove}
            </Button>
          )}
        </span>
      </div>
    </li>
  )
}

/** The queue: each photo's step, progress and reason; 重试, 放弃, 清掉已传完的. */
export function UploadQueueList({ bookId, items }: { bookId: string; items: UploadItem[] }) {
  const now = useNow(items.some((i) => i.status === 'waiting'))
  if (items.length === 0) return null
  const done = items.filter(isFinished).length
  const working = items.some((i) => isActive(i) || i.status === 'queued' || i.status === 'waiting')
  return (
    <section aria-label={q.heading} className="flex flex-col gap-1">
      <div className="flex items-baseline justify-between gap-3">
        <h3 className="m-0 text-body font-semibold">{q.summary(done, items.length)}</h3>
        {done > 0 && (
          <Button variant="link" onClick={() => albumUploads().clearFinished(bookId)}>
            {q.clearDone}
          </Button>
        )}
      </div>
      {working && <p className="m-0 text-secondary text-ink-3">{q.keepOpen}</p>}
      <ul className="m-0 list-none p-0">
        {items.map((i) => (
          <QueueRow key={i.key} item={i} now={now} />
        ))}
      </ul>
    </section>
  )
}

/** My registrations the server still holds, which this phone no longer has in its queue: 放弃 frees the space. */
export function PendingList({ bookId, pending }: { bookId: string; pending: AlbumPhoto[] }) {
  const qc = useQueryClient()
  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<unknown>(null)
  if (pending.length === 0) return null
  const giveUp = async (p: AlbumPhoto) => {
    setBusy(p.id)
    setError(null)
    try {
      await deleteAlbumPhoto(bookId, p)
    } catch (err) {
      setError(err)
    } finally {
      setBusy(null)
      void qc.invalidateQueries({ queryKey: keys.album(bookId) })
    }
  }
  return (
    <section aria-label={album.pending.heading} className="flex flex-col gap-1">
      <h3 className="m-0 text-body font-semibold">{album.pending.heading}</h3>
      <p className="m-0 text-secondary text-ink-3">{album.pending.hint}</p>
      <ul className="m-0 list-none p-0">
        {pending.map((p) => (
          <li
            key={p.id}
            className="flex items-center justify-between gap-2 border-t border-divider py-1 first:border-t-0"
          >
            <span className="flex min-w-0 flex-col">
              <span className="truncate text-body">{p.filename}</span>
              <span className="text-label text-ink-3">{album.pending.row(formatBytes(p.size))}</span>
            </span>
            <Button variant="link" busy={busy === p.id} onClick={() => void giveUp(p)}>
              {q.giveUp}
            </Button>
          </li>
        ))}
      </ul>
      {error !== null && <p className="m-0 text-secondary text-attention">{errorText(error)}</p>}
    </section>
  )
}

interface PanelProps {
  bookId: string
  destinationLabel: string
  onChangeDestination: () => void
  onFiles: (files: File[]) => void
  items: UploadItem[]
  pending: AlbumPhoto[]
  libraryRef?: RefObject<HTMLLabelElement | null>
  highlight?: boolean
}

/** 传照片: where they go, the two pickers, the queue and what was left last time. */
export function UploadPanel(props: PanelProps) {
  return (
    <Card
      as="section"
      aria-label={album.upload.heading}
      className={cn('flex flex-col gap-3', props.highlight && 'border-accent')}
    >
      <div className="flex flex-wrap items-center justify-between gap-x-3">
        <p className="m-0 min-w-0 text-body">
          <span className="text-ink-3">{album.upload.to} </span>
          <span className="font-semibold">{props.destinationLabel}</span>
        </p>
        <Button variant="link" onClick={props.onChangeDestination}>
          {album.upload.change}
        </Button>
      </div>
      <Pickers onFiles={props.onFiles} libraryRef={props.libraryRef} />
      <p className="m-0 text-label text-ink-3">{album.upload.original}</p>
      <UploadQueueList bookId={props.bookId} items={props.items} />
      <PendingList bookId={props.bookId} pending={props.pending} />
    </Card>
  )
}
