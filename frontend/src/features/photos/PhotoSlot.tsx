import { lazy, Suspense, useState } from 'react'
import { useAttachmentsById } from '@/api/attachments'
import type { PhotoTarget, PhotoUploadParts } from '@/api/attachments.types'
import { useBook, useNamedMembers } from '@/api/books'
import { isApiError } from '@/api/errors'
import { MAX_PHOTOS, usePhotoWrite } from '@/api/photos'
import type { Attachment, Member } from '@/api/types'
import { Button, ConflictNotice, ErrorState, Skeleton, StatusTag, useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { AuthImage, useRemoveAttachment } from '@/features/attachments'
import { useUndo } from '@/features/ledger/useUndo'
import { useBookId } from '@/layouts/useBookId'
import { cn } from '@/lib/cn'
import { errorCode, errorText, isConflict } from '@/lib/errors'
import { PhotoFigure } from './PhotoFigure'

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
 * The 配图 where the design shows them (product design §8.6): the main
 * picture with its credit, then every picture of the target (up to 6) with
 * 设为主图 and 删. Adding never replaces. Nothing at all when there is no
 * picture and the book is read-only (ui.md §6: no empty slot).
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
  const [error, setError] = useState<string | null>(null)
  const locked = readOnly || Boolean(overview.data?.book.archived)
  const myName = members.find((m) => m.id === me)?.name ?? copy.common.you
  const main = list.photos.find((p) => p.id === primaryId) ?? list.photos[0]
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
      {main && <PhotoFigure bookId={bookId} photo={main} alt={alt} />}
      {list.photos.length > 1 || (!locked && list.photos.length > 0) ? (
        <PhotoList
          photos={list.photos}
          mainId={main?.id ?? null}
          alt={alt}
          locked={locked}
          busy={primary.busy || removal.busy}
          onPrimary={(p) => primary.choose(p.id, targetVersion)}
          onRemove={(p) => removal.remove(p)}
        />
      ) : null}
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
      {!locked &&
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
            myName={myName}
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

interface PhotoListProps {
  photos: Attachment[]
  mainId: string | null
  alt: string
  locked: boolean
  busy: boolean
  onPrimary: (p: Attachment) => void
  onRemove: (p: Attachment) => void
}

/** Every picture of the target, small, with which one is main and what can be done with each. */
function PhotoList({ photos, mainId, alt, locked, busy, onPrimary, onRemove }: PhotoListProps) {
  return (
    <ul aria-label={t.all(photos.length)} className="m-0 grid list-none grid-cols-3 gap-2 p-0">
      {photos.map((p, i) => (
        <li key={p.id} className="flex flex-col gap-1">
          <AuthImage
            bookId={p.book_id}
            url={p.urls.thumb}
            alt={t.nth(alt, i + 1)}
            className="aspect-square w-full rounded-control object-cover"
            skeletonClassName="aspect-square w-full"
          />
          {p.id === mainId ? (
            <StatusTag tone="accent" className="self-start">
              {t.primary}
            </StatusTag>
          ) : (
            !locked && (
              <Button
                variant="link"
                className="justify-start"
                aria-label={t.makePrimaryNamed(i + 1)}
                disabled={busy}
                onClick={() => onPrimary(p)}
              >
                {t.makePrimary}
              </Button>
            )
          )}
          {!locked && (
            <Button
              variant="link"
              className="justify-start text-removed"
              aria-label={t.removeNamed(i + 1)}
              disabled={busy}
              onClick={() => onRemove(p)}
            >
              {t.removeShort}
            </Button>
          )}
        </li>
      ))}
    </ul>
  )
}
