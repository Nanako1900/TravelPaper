import { lazy, Suspense, useState } from 'react'
import { useAttachmentsById } from '@/api/attachments'
import type { PhotoTarget, PhotoUploadParts } from '@/api/attachments.types'
import { useBook, useNamedMembers } from '@/api/books'
import { isApiError } from '@/api/errors'
import { MAX_PHOTOS, usePhotoWrite } from '@/api/photos'
import type { Attachment, Member } from '@/api/types'
import { Button, ChevronLeftIcon, ConflictNotice, ErrorState, Skeleton, useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { useRemoveAttachment } from '@/features/attachments'
import { useUndo } from '@/features/ledger/useUndo'
import { useBookId } from '@/layouts/useBookId'
import { cn } from '@/lib/cn'
import { errorCode, errorText, isConflict } from '@/lib/errors'
import { PhotoFigure } from './PhotoFigure'
import { PhotoList, PhotoStrip } from './PhotoList'

const PhotoSheet = lazy(() => import('./PhotoSheet'))

const t = copy.photos

export interface PhotoSlotProps {
  target: PhotoTarget
  /** The target's `photo_ids`: every picture, oldest first (left out by the server when none). */
  photoIds: readonly string[] | undefined
  /** The main one: the day's `photo_id`, the item's or book's `cover_photo_id` (the earliest unless chosen). */
  primaryId: string | null
  /** The version of that day, item or book the person saw: If-Match when choosing the main one. */
  targetVersion: number
  alt: string
  /** A stay or sight item. */
  isPlace?: boolean
  readOnly?: boolean
  /** Words for a book cover instead of a 配图. */
  cover?: boolean
  /** The place is for changing pictures already (an editor, 换封面): the controls are always open. */
  managing?: boolean
  className?: string
}

function nameOf(id: unknown, me: string, members: Member[]): string | null {
  if (typeof id !== 'string') return null
  return id === me ? copy.common.you : (members.find((m) => m.id === id)?.name ?? null)
}

/** The target's pictures that could be read, in order; a 404 (deleted meanwhile) is left out. */
function usePhotos(bookId: string, ids: readonly string[]) {
  const { entries } = useAttachmentsById(bookId, ids)
  const photos: Attachment[] = []
  let pending = false
  let error: unknown = null
  for (const { query } of entries) {
    if (query.isSuccess) photos.push(query.data)
    else if (query.isPending) pending = true
    else if (errorCode(query.error) !== 'not_found') error ??= query.error
  }
  const retry = () => entries.forEach(({ query }) => query.isError && void query.refetch())
  return { photos, pending: pending && photos.length === 0, error, retry }
}

interface PrimaryConflict {
  photoId: string
  by: string | null
  version: number
}

/** Pick the main picture, with 撤回 and a ConflictNotice when the target changed meanwhile. */
function usePrimary(bookId: string, target: PhotoTarget, me: string, members: Member[]) {
  const write = usePhotoWrite(bookId)
  const toast = useUndoToast()
  const undo = useUndo(bookId)
  const [conflict, setConflict] = useState<PrimaryConflict | null>(null)
  const [error, setError] = useState<string | null>(null)
  const choose = (photoId: string, version: number) => {
    setConflict(null)
    setError(null)
    write.mutate(
      { kind: 'primary', target, version, photoId },
      {
        onSuccess: ({ changeSetId }) => toast.show({ message: t.toast.primary, onUndo: undo(changeSetId) }),
        onError: (err) => {
          const current = isApiError(err)
            ? (err.details.current as { version?: number; updated_by_member_id?: unknown } | undefined)
            : undefined
          if (isConflict(err) && typeof current?.version === 'number')
            setConflict({ photoId, by: nameOf(current.updated_by_member_id, me, members), version: current.version })
          else setError(errorText(err))
        },
      },
    )
  }
  return { choose, conflict, error, reset: () => setConflict(null), busy: write.isPending }
}

/**
 * The 配图 where the design shows them (product design §8.6): one picture
 * with its credit, and a strip of small ones when there are several. What can
 * be done with them (设为主图, 删, 再加) opens under 配图, so a page about the
 * day starts with the day. Adding never replaces. Nothing at all when there is
 * no picture and the book is read-only (ui.md §6: no empty slot).
 */
export function PhotoSlot(props: PhotoSlotProps) {
  const { target, photoIds, primaryId, targetVersion, alt, isPlace = false, readOnly = false, cover = false } = props
  const bookId = useBookId()
  const overview = useBook(bookId)
  const me = overview.data?.book.me ?? ''
  const members = useNamedMembers(bookId, overview.data?.members)
  const ids = photoIds ?? (primaryId ? [primaryId] : [])
  const list = usePhotos(bookId, ids)
  const add = usePhotoWrite(bookId)
  const primary = usePrimary(bookId, target, me, members)
  const removal = useRemoveAttachment(bookId, t.toast.removed)
  const toast = useUndoToast()
  const undo = useUndo(bookId)
  const [open, setOpen] = useState(false)
  const [expanded, setExpanded] = useState(false)
  const [shownId, setShownId] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const locked = readOnly || Boolean(overview.data?.book.archived)
  const main = list.photos.find((p) => p.id === primaryId) ?? list.photos[0]
  const shown = list.photos.find((p) => p.id === shownId) ?? main
  const controls = !locked && (props.managing || expanded || list.photos.length === 0)
  const words = cover ? t.coverWords : t.photoWords

  const save = (file: File, parts: PhotoUploadParts) => {
    setError(null)
    add.mutate(
      { kind: 'add', file, parts },
      {
        onSuccess: ({ changeSetId }) => {
          toast.show({ message: t.toast.added, onUndo: undo(changeSetId) })
          setOpen(false)
        },
        onError: (err) => setError(photoErrorText(err)),
      },
    )
  }

  if (ids.length === 0 && locked) return null
  return (
    <div className={cn('flex flex-col gap-2', props.className)}>
      {list.pending && <Skeleton className="aspect-[3/2] max-h-56 w-full rounded-control" />}
      {list.error !== null && <ErrorState title={t.loadFailed} error={list.error} onRetry={list.retry} />}
      {shown && (
        <PhotoFigure
          bookId={bookId}
          photo={shown}
          alt={alt}
          action={
            !locked && !props.managing ? (
              <DisclosureButton open={expanded} onToggle={() => setExpanded((v) => !v)} />
            ) : null
          }
        />
      )}
      {controls && list.photos.length > 0 && (
        <PhotoList
          photos={list.photos}
          mainId={main?.id ?? null}
          alt={alt}
          busy={primary.busy || removal.busy}
          onPrimary={(p) => {
            setShownId(null)
            primary.choose(p.id, targetVersion)
          }}
          onRemove={(p) => removal.remove(p)}
        />
      )}
      {!controls && list.photos.length > 1 && (
        <PhotoStrip photos={list.photos} shownId={shown?.id ?? null} alt={alt} onShow={(p) => setShownId(p.id)} />
      )}
      {primary.conflict && (
        <ConflictNotice
          by={primary.conflict.by}
          theirs={t.theirs}
          onUseTheirs={primary.reset}
          onUseMine={() => primary.conflict && primary.choose(primary.conflict.photoId, primary.conflict.version)}
          busy={primary.busy}
        />
      )}
      {removal.conflict && (
        <ConflictNotice
          by={nameOf(removal.conflict.updated_by_member_id, me, members)}
          theirs={t.theirs}
          onUseTheirs={removal.reset}
          onUseMine={() => removal.conflict && removal.remove(removal.conflict)}
          mineLabel={words.remove}
          busy={removal.busy}
        />
      )}
      {(primary.error ?? removal.error) && (
        <p role="alert" className="m-0 text-secondary text-payable">
          {primary.error ?? removal.error}
        </p>
      )}
      {controls &&
        (ids.length < MAX_PHOTOS ? (
          <Button
            variant="link"
            className="self-start"
            onClick={() => {
              setError(null)
              setOpen(true)
            }}
          >
            {ids.length === 0 ? words.add : words.addMore}
          </Button>
        ) : (
          <p className="m-0 text-label text-ink-3">{t.full(MAX_PHOTOS)}</p>
        ))}
      {open && (
        <Suspense fallback={null}>
          <PhotoSheet
            title={cover ? t.sheet.titleCover : t.sheet.titleAdd}
            target={target}
            isPlace={isPlace}
            busy={add.isPending}
            error={error}
            onSubmit={save}
            onClose={() => setOpen(false)}
          />
        </Suspense>
      )}
    </div>
  )
}

/** 配图 ⌄ — opens what can be done with the pictures. */
function DisclosureButton({ open, onToggle }: { open: boolean; onToggle: () => void }) {
  return (
    <Button variant="link" className="flex-none" aria-expanded={open} onClick={onToggle}>
      {t.heading}
      <ChevronLeftIcon
        className={cn('size-4 transition-transform motion-reduce:transition-none', open ? 'rotate-90' : '-rotate-90')}
      />
    </Button>
  )
}

/** A refused 配图 in words: the photo rules by name, a bad credit, or the usual mapping. */
function photoErrorText(err: unknown): string {
  if (isApiError(err) && err.code === 'rule_violation') {
    const rule = typeof err.details.rule === 'string' ? err.details.rule : ''
    return t.rule[rule] ?? errorText(err)
  }
  const fields = isApiError(err) && Array.isArray(err.details.fields) ? (err.details.fields as unknown[]) : []
  if (fields.includes('photo')) return t.creditRefused
  if (fields.includes('file') || fields.includes('mime')) return copy.attachments.upload.invalidFile
  return errorText(err)
}
