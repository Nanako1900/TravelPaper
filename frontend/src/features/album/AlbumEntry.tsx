import { Link } from 'react-router'
import { useAlbumSummary } from '@/api/album'
import { routes } from '@/app/paths'
import { buttonClass } from '@/components/ui'
import { album } from '@/copy/album'
import { cn } from '@/lib/cn'

interface Props {
  bookId: string
  /** A day's photos, or (with `itemId`) one 景点's on that day; neither: the whole album. */
  date?: string
  itemId?: string
  /** No 传照片 on an archived book. */
  readOnly?: boolean
  className?: string
}

/**
 * 这里的照片 N 张 / 这一天的照片 N 张 / 图册 · N 张, leading to the album
 * filtered to this place, with 传照片 straight into it (README "图册"). The
 * count comes from the album summary (kept on the phone), so it shows offline.
 */
export function AlbumEntry({ bookId, date, itemId, readOnly = false, className }: Props) {
  const summary = useAlbumSummary(bookId).data
  const count = itemId
    ? (summary?.by_item.find((x) => x.item_id === itemId)?.count ?? 0)
    : date
      ? (summary?.by_date.find((x) => x.date === date)?.count ?? 0)
      : (summary?.total ?? 0)
  const label = itemId ? album.entry.here(count) : date ? album.entry.thisDay(count) : album.entry.book(count)
  const target = { date, item: itemId }
  return (
    <div className={cn('flex flex-wrap items-center justify-between gap-x-3', className)}>
      <Link to={routes.album(bookId, target)} className="flex min-h-target items-center text-[14px] font-medium">
        {label}
      </Link>
      {!readOnly && (
        <Link to={routes.album(bookId, { ...target, upload: true })} className={buttonClass({ variant: 'link' })}>
          {album.entry.upload}
        </Link>
      )}
    </div>
  )
}
