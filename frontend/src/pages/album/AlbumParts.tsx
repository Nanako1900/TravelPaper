import { useState } from 'react'
import { Link } from 'react-router'
import { useAlbumWrite } from '@/api/album'
import type { AlbumPhoto } from '@/api/album.types'
import { Button, Card, useUndoToast } from '@/components/ui'
import { album } from '@/copy/album'
import { cn } from '@/lib/cn'
import { errorText } from '@/lib/errors'
import { isStandalone } from '@/lib/standalone'
import type { AlbumScope, AlbumView } from './grouping'
import type { ZipWhat } from './useZipDownload'

export interface Chip {
  key: string
  label: string
  to: string
  current: boolean
}

/** 全部 · 第1天 … · 未归类 (and the 景点 when one is picked), sideways on a phone. */
export function FilterChips({ chips }: { chips: Chip[] }) {
  return (
    <nav aria-label={album.filter.label} className="-mx-page overflow-x-auto px-page [scrollbar-width:none]">
      <ul className="m-0 flex w-max list-none gap-2 p-0">
        {chips.map((c) => (
          <li key={c.key}>
            <Link
              to={c.to}
              replace
              preventScrollReset
              aria-current={c.current ? 'page' : undefined}
              className={cn(
                'inline-flex min-h-target items-center rounded-pill border px-3.5 text-[14px] whitespace-nowrap no-underline',
                c.current ? 'border-ink bg-ink text-white hover:text-white' : 'border-line-strong bg-surface text-ink',
              )}
            >
              {c.label}
            </Link>
          </li>
        ))}
      </ul>
    </nav>
  )
}

/** 按天 | 按景点 (a pressed state, not only a colour). */
export function ViewToggle({ view, onView }: { view: AlbumView; onView: (v: AlbumView) => void }) {
  const opt = (v: AlbumView, label: string) => (
    <button
      type="button"
      aria-pressed={view === v}
      onClick={() => onView(v)}
      className={cn(
        'min-h-target flex-1 rounded-control px-3 text-[14px]',
        view === v ? 'bg-surface font-semibold text-ink shadow-[0_0_0_1px_var(--color-line-strong)]' : 'text-ink-2',
      )}
    >
      {label}
    </button>
  )
  return (
    <div role="group" aria-label={album.view.label} className="flex gap-1 rounded-control bg-muted p-1">
      {opt('day', album.view.byDay)}
      {opt('place', album.view.byPlace)}
    </div>
  )
}

interface SelectionProps {
  count: number
  total: number
  canDelete: boolean
  readOnly: boolean
  busy: string | null
  onAll: () => void
  onDownload: () => void
  onMove: () => void
  onDelete: () => void
  onDone: () => void
}

/** On top while choosing (clear of the bottom tabs and 记一笔): how many, and what to do with them. */
export function SelectionBar(p: SelectionProps) {
  const s = album.select
  const none = p.count === 0
  return (
    <div
      role="region"
      aria-label={s.count(p.count)}
      className="sticky top-0 z-20 flex flex-col gap-1 border-b border-line bg-surface px-page py-2"
    >
      <div className="flex items-center justify-between gap-2">
        <span className="text-body font-semibold" aria-live="polite">
          {s.count(p.count)}
        </span>
        <span className="flex gap-3">
          <Button variant="link" onClick={p.onAll}>
            {p.count === p.total && p.total > 0 ? s.none : s.all}
          </Button>
          <Button variant="link" onClick={p.onDone}>
            {s.done}
          </Button>
        </span>
      </div>
      <div className="flex flex-wrap gap-2">
        <Button disabled={none} busy={p.busy === 'selection'} onClick={p.onDownload}>
          {s.download}
        </Button>
        {!p.readOnly && (
          <Button disabled={none} onClick={p.onMove}>
            {s.move}
          </Button>
        )}
        {!p.readOnly && (
          <Button disabled={none || !p.canDelete} className="text-removed" onClick={p.onDelete}>
            {s.delete}
          </Button>
        )}
      </div>
      {!none && !p.canDelete && !p.readOnly && <p className="m-0 text-label text-ink-3">{s.notMine}</p>}
    </div>
  )
}

/** 下载原图: this day / this 景点 / 未归类 as a ZIP, or the whole book. */
export function DownloadBlock({
  scope,
  busy,
  onZip,
}: {
  scope: AlbumScope
  busy: string | null
  onZip: (tag: string, what: ZipWhat) => void
}) {
  const d = album.download
  const here = scope.itemId
    ? { label: d.place, filter: { item_id: scope.itemId } }
    : scope.date
      ? { label: d.day, filter: { date: scope.date } }
      : scope.unsorted
        ? { label: d.unsorted, filter: { unsorted: true } }
        : null
  return (
    <Card as="section" aria-label={d.heading} className="flex flex-col gap-2">
      <h2 className="m-0 text-section font-bold">{d.heading}</h2>
      <p className="m-0 text-secondary text-ink-3">{d.hint}</p>
      <div className="flex flex-wrap gap-2">
        {here && (
          <Button busy={busy === 'here'} onClick={() => onZip('here', { filter: here.filter })}>
            {here.label}
          </Button>
        )}
        <Button busy={busy === 'all'} onClick={() => onZip('all', { filter: {} })}>
          {d.all}
        </Button>
      </div>
      {isStandalone() && <p className="m-0 text-label text-ink-3">{d.standalone}</p>}
    </Card>
  )
}

/** 我删掉的: my photos in their 30 days, each with 恢复. */
export function DeletedSection({ bookId, photos }: { bookId: string; photos: AlbumPhoto[] }) {
  const write = useAlbumWrite(bookId)
  const toast = useUndoToast()
  const [busy, setBusy] = useState<string | null>(null)
  if (photos.length === 0) return null
  const restore = (p: AlbumPhoto) => {
    setBusy(p.id)
    write.mutate(
      { kind: 'restore', photos: [p] },
      {
        onSuccess: () => toast.show({ message: album.select.restored(1) }),
        onError: (err) => toast.show({ message: errorText(err) }),
        onSettled: () => setBusy(null),
      },
    )
  }
  return (
    <details className="rounded-card border border-line bg-surface p-card">
      <summary className="min-h-target cursor-pointer text-body font-semibold">
        {album.deleted.heading} · {album.count(photos.length)}
      </summary>
      <p className="m-0 mb-1 text-secondary text-ink-3">{album.deleted.hint}</p>
      <ul className="m-0 list-none p-0">
        {photos.map((p) => (
          <li key={p.id} className="flex items-center justify-between gap-2 border-t border-divider py-1">
            <span className="min-w-0 truncate text-body">{p.filename}</span>
            <Button variant="link" busy={busy === p.id} onClick={() => restore(p)}>
              {album.deleted.restore}
            </Button>
          </li>
        ))}
      </ul>
    </details>
  )
}
