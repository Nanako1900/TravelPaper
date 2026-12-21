import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useMemo, useRef, useState } from 'react'
import { useSearchParams } from 'react-router'
import { useAlbumPhotos, useAlbumSummary, useAlbumWrite, useMyAlbumPhotos } from '@/api/album'
import type { AlbumPhoto } from '@/api/album.types'
import { useBook } from '@/api/books'
import { keys } from '@/api/keys'
import { routes } from '@/app/paths'
import { Button, EmptyState, ErrorState, LoadingRegion, PageHeader, Skeleton, useUndoToast } from '@/components/ui'
import { album, formatBytes } from '@/copy/album'
import { albumUploads, setAlbumChangedHandler, useAlbumUploads } from '@/features/album/albumUploads'
import { useBookId } from '@/layouts/useBookId'
import { errorText } from '@/lib/errors'
import { DeletedSection, DownloadBlock, FilterChips, SelectionBar, ViewToggle, type Chip } from './AlbumParts'
import { DestinationSheet } from './DestinationSheet'
import {
  canDelete,
  defaultDestination,
  destinationOfPlace,
  filterOf,
  groupPhotos,
  placeOfDestination,
  scopeOf,
  type AlbumScope,
  type Place,
} from './grouping'
import { PhotoViewer } from './PhotoViewer'
import { PhotoWall } from './PhotoWall'
import { UploadPanel } from './UploadPanel'
import { useAlbumNames } from './useAlbumNames'
import { useZipDownload } from './useZipDownload'

/**
 * 图册 is a tab: no 返回 on its own (a day is one of its own filters). Opened
 * on one 景点 from its item, 返回 goes back to the item.
 */
function backOf(bookId: string, scope: AlbumScope): string | undefined {
  return scope.itemId && scope.date ? routes.item(bookId, scope.date, scope.itemId) : undefined
}

function WallSkeleton() {
  return (
    <LoadingRegion>
      <div className="grid grid-cols-3 gap-0.5">
        {Array.from({ length: 12 }, (_, i) => (
          <Skeleton key={i} className="aspect-square rounded-none" />
        ))}
      </div>
    </LoadingRegion>
  )
}

/** Fetch the next page when the end of the wall scrolls near. */
function useMoreOnScroll(more: boolean, load: () => void) {
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const el = ref.current
    if (!el || !more || typeof IntersectionObserver === 'undefined') return
    const io = new IntersectionObserver((e) => e.some((x) => x.isIntersecting) && load(), { rootMargin: '600px' })
    io.observe(el)
    return () => io.disconnect()
  }, [more, load])
  return ref
}

/** 图册 /b/:bookId/album (a bottom tab) — everyone's originals by day and 景点 (README "图册"). */
export function AlbumPage() {
  const bookId = useBookId()
  const qc = useQueryClient()
  const toast = useUndoToast()
  const [params, setParams] = useSearchParams()
  const scope = scopeOf(params)
  const overview = useBook(bookId).data
  const book = overview?.book
  const readOnly = book?.archived ?? false
  const summary = useAlbumSummary(bookId)
  const list = useAlbumPhotos(bookId, filterOf(scope))
  const pending = useMyAlbumPhotos(bookId, 'uploading')
  const deleted = useMyAlbumPhotos(bookId, 'deleted')
  const uploads = useAlbumUploads(bookId, book?.me ?? null)
  const names = useAlbumNames(bookId, overview)
  const write = useAlbumWrite(bookId)
  const zip = useZipDownload(bookId)
  const uploadRef = useRef<HTMLLabelElement>(null)

  const scopeKey = `${scope.date}|${scope.itemId}|${scope.unsorted}`
  const [dest, setDest] = useState({ key: scopeKey, place: placeOfDestination(defaultDestination(scope)) })
  const place = dest.key === scopeKey ? dest.place : placeOfDestination(defaultDestination(scope))
  const [sheet, setSheet] = useState<'dest' | 'move' | null>(null)
  const [moving, setMoving] = useState<AlbumPhoto[]>([])
  const [selecting, setSelecting] = useState(false)
  const [selected, setSelected] = useState<Set<string>>(new Set())

  useEffect(() => {
    setAlbumChangedHandler((id) => void qc.invalidateQueries({ queryKey: keys.album(id) }))
  }, [qc])

  // 传照片 from a day or a 景点: bring the pickers into view (a picker opens only from a tap).
  const wantsUpload = params.get('upload') === '1'
  useEffect(() => {
    if (!wantsUpload) return
    uploadRef.current?.scrollIntoView?.({ block: 'center' })
    uploadRef.current?.focus()
  }, [wantsUpload])

  const photos = useMemo(() => list.data?.pages.flatMap((p) => p.items) ?? [], [list.data])
  const groups = useMemo(() => groupPhotos(photos, names.itemOrder), [photos, names.itemOrder])
  const more = useMoreOnScroll(Boolean(list.hasNextPage) && !list.isFetchingNextPage, () => void list.fetchNextPage())
  const photoId = params.get('photo')
  const viewIndex = photoId ? photos.findIndex((p) => p.id === photoId) : -1
  const me = book?.me ?? ''
  const chosen = photos.filter((p) => selected.has(p.id))
  const mine = (p: AlbumPhoto) => !readOnly && p.uploaded_by_member_id === me

  const setParam = (k: string, v: string | null, replace = true) => {
    const next = new URLSearchParams(params)
    if (v === null) next.delete(k)
    else next.set(k, v)
    setParams(next, { replace, preventScrollReset: true })
  }

  const queued = new Set(uploads.flatMap((u) => [u.photo?.id, u.savedPhotoId]).filter(Boolean))
  const leftOver = (pending.data?.items ?? []).filter((p) => !queued.has(p.id))

  const addFiles = (files: File[]) => {
    if (!book || files.length === 0) return
    albumUploads().add(files, {
      bookId,
      owner: book.me,
      destination: destinationOfPlace(place),
      maxFileBytes: summary.data?.max_file_bytes ?? null,
    })
    if (wantsUpload) setParam('upload', null)
  }

  const runWrite = (kind: 'move' | 'delete', targets: AlbumPhoto[], destination?: Place) => {
    write.mutate(
      kind === 'move'
        ? { kind, photos: targets, destination: destinationOfPlace(destination!) }
        : { kind, photos: targets },
      {
        onSuccess: (items) => {
          setSheet(null)
          setSelected(new Set())
          if (kind === 'move') return toast.show({ message: album.select.moved(items.length) })
          if (photoId && targets.some((t) => t.id === photoId)) setParam('photo', null)
          toast.show({
            message: album.select.deleted(items.length),
            onUndo: () =>
              write.mutate(
                { kind: 'restore', photos: items },
                {
                  onSuccess: (r) => toast.show({ message: album.select.restored(r.length) }),
                  onError: (e) => toast.show({ message: errorText(e) }),
                },
              ),
          })
        },
        onError: (err) => toast.show({ message: errorText(err) }),
      },
    )
  }

  const placeLabel = (p: Place) => {
    if (p.kind === 'auto') return album.upload.auto
    if (p.kind === 'unsorted') return album.dest.unsorted
    const day = names.wall.day(p.date)
    return p.kind === 'item' ? album.upload.destPlace(day, names.wall.place(p.itemId) ?? '') : day
  }

  const chips: Chip[] = [
    {
      key: 'all',
      label: album.filter.all,
      to: routes.album(bookId),
      current: !scope.date && !scope.itemId && !scope.unsorted,
    },
    ...names.dayChoices.map((d) => ({
      key: d.date,
      label: d.label,
      to: routes.album(bookId, { date: d.date }),
      current: scope.date === d.date && !scope.itemId,
    })),
    ...(scope.itemId
      ? [{ key: 'item', label: names.wall.place(scope.itemId) ?? album.group.goneItem, to: '#', current: true }]
      : []),
    ...((summary.data?.unsorted ?? 0) > 0 || scope.unsorted
      ? [
          {
            key: 'unsorted',
            label: album.filter.unsorted,
            to: `${routes.album(bookId)}?unsorted=1`,
            current: scope.unsorted,
          },
        ]
      : []),
  ].map((c) =>
    scope.view === 'place' && c.to !== '#' ? { ...c, to: `${c.to}${c.to.includes('?') ? '&' : '?'}by=place` } : c,
  )

  const sub = summary.data && (
    <p className="m-0 px-page text-secondary text-ink-3">
      {album.count(summary.data.total)} ·{' '}
      {album.usage(formatBytes(summary.data.used_bytes), formatBytes(summary.data.quota_bytes))}
    </p>
  )

  let wall
  if (list.isPending) wall = <WallSkeleton />
  else if (list.isError) wall = <ErrorState error={list.error} onRetry={() => list.refetch()} />
  else if (photos.length === 0)
    wall = (
      <div className="px-page">
        <EmptyState message={scope.date || scope.itemId || scope.unsorted ? album.emptyFiltered : album.empty} />
      </div>
    )
  else
    wall = (
      <>
        <PhotoWall
          bookId={bookId}
          groups={groups}
          view={scope.itemId ? 'day' : scope.view}
          names={names.wall}
          flat={Boolean(scope.itemId)}
          selecting={selecting}
          selected={selected}
          onOpen={(p) => setParam('photo', p.id, false)}
          onToggle={(p) =>
            setSelected((s) => {
              const n = new Set(s)
              if (n.has(p.id)) n.delete(p.id)
              else n.add(p.id)
              return n
            })
          }
        />
        <div ref={more} />
        {list.hasNextPage && (
          <div className="px-page">
            <Button busy={list.isFetchingNextPage} onClick={() => void list.fetchNextPage()}>
              {album.loadMore}
            </Button>
          </div>
        )}
      </>
    )

  return (
    <div className="flex flex-col gap-4 pb-8">
      <PageHeader
        title={album.title}
        eyebrow={book?.title}
        backTo={backOf(bookId, scope)}
        action={
          photos.length > 0 && (
            <Button
              pill
              onClick={() => {
                setSelecting((s) => !s)
                setSelected(new Set())
              }}
            >
              {selecting ? album.select.done : album.select.start}
            </Button>
          )
        }
      />
      {sub}
      {selecting && (
        <SelectionBar
          count={chosen.length}
          total={photos.length}
          canDelete={canDelete(chosen, me)}
          readOnly={readOnly}
          busy={zip.busy}
          onAll={() => setSelected(chosen.length === photos.length ? new Set() : new Set(photos.map((p) => p.id)))}
          onDownload={() => void zip.start('selection', { ids: chosen.map((p) => p.id) })}
          onMove={() => {
            setMoving(chosen)
            setSheet('move')
          }}
          onDelete={() => runWrite('delete', chosen)}
          onDone={() => {
            setSelecting(false)
            setSelected(new Set())
          }}
        />
      )}
      <div className="flex flex-col gap-3 px-page">
        <FilterChips chips={chips} />
        {!scope.itemId && (
          <ViewToggle view={scope.view} onView={(v) => setParam('by', v === 'place' ? 'place' : null)} />
        )}
        {readOnly ? (
          <p className="m-0 text-secondary text-ink-3">{album.upload.archived}</p>
        ) : (
          <UploadPanel
            bookId={bookId}
            destinationLabel={placeLabel(place)}
            onChangeDestination={() => setSheet('dest')}
            onFiles={addFiles}
            items={uploads}
            pending={leftOver}
            libraryRef={uploadRef}
            highlight={wantsUpload}
          />
        )}
      </div>
      {wall}
      <div className="flex flex-col gap-3 px-page">
        {photos.length > 0 && <DownloadBlock scope={scope} busy={zip.busy} onZip={(t, w) => void zip.start(t, w)} />}
        <DeletedSection bookId={bookId} photos={deleted.data?.items ?? []} />
      </div>
      {sheet && (
        <DestinationSheet
          open
          bookId={bookId}
          days={names.dayChoices}
          mode={sheet === 'dest' ? 'upload' : 'move'}
          title={sheet === 'dest' ? album.dest.title : album.dest.moveTitle(moving.length)}
          initial={
            sheet === 'dest' ? place : placeOfDestination({ date: moving[0]?.date, item_id: moving[0]?.item_id })
          }
          busy={write.isPending}
          onClose={() => setSheet(null)}
          onPick={(p) => {
            if (sheet === 'dest') {
              setDest({ key: scopeKey, place: p })
              setSheet(null)
            } else runWrite('move', moving, p)
          }}
        />
      )}
      {viewIndex >= 0 && book && (
        <PhotoViewer
          bookId={bookId}
          photos={photos}
          index={viewIndex}
          names={names.viewer}
          readOnly={readOnly}
          canDelete={mine}
          onIndex={(i) => setParam('photo', photos[i]!.id)}
          onClose={() => setParam('photo', null)}
          onMove={(p) => {
            setMoving([p])
            setSheet('move')
          }}
          onDelete={(p) => runWrite('delete', [p])}
        />
      )}
    </div>
  )
}
