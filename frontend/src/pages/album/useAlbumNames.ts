import { useQueries } from '@tanstack/react-query'
import { useMemo } from 'react'
import type { AlbumPhoto } from '@/api/album.types'
import { useNamedMembers } from '@/api/books'
import { dayQuery } from '@/api/days'
import type { BookOverview } from '@/api/types'
import { album } from '@/copy/album'
import { formatDayLabel, formatMonthDay } from '@/lib/time'
import { dayNumber } from './grouping'
import type { WallNames } from './PhotoWall'
import type { ViewerNames } from './PhotoViewer'

/**
 * How the album names days, 景点 and people. 景点 titles come from the days
 * (the trip's days are usually in the cache already, from the warm-up);
 * people who left are named from GET /members.
 */
export function useAlbumNames(bookId: string, overview: BookOverview | undefined) {
  const dates = useMemo(() => overview?.days.map((d) => d.date) ?? [], [overview])
  const days = useQueries({ queries: dates.map((d) => dayQuery(bookId, d)) })
  const members = useNamedMembers(bookId, overview?.members)
  const items = new Map<string, { title: string; order: number }>()
  for (const q of days) q.data?.items.forEach((it, i) => items.set(it.id, { title: it.title, order: i }))

  const day = (date: string) => {
    const n = dayNumber(dates, date)
    return n === null ? formatDayLabel(date) : album.group.day(n, formatDayLabel(date))
  }
  const place = (itemId: string) => items.get(itemId)?.title ?? null
  const wall: WallNames = { day, place }
  const viewer: ViewerNames = {
    member: (id) => members.find((m) => m.id === id)?.name ?? album.viewer.left,
    where: (p: AlbumPhoto) => {
      if (!p.date) return album.viewer.unsorted
      const title = p.item_id ? place(p.item_id) : null
      return title ? `${day(p.date)} · ${title}` : day(p.date)
    },
    timezone: overview?.book.timezone ?? 'UTC',
  }
  const itemOrder = new Map([...items].map(([id, v]) => [id, v.order]))
  /** For the filter chips and the destination sheet: 第1天 3/4. */
  const dayChoices = dates.map((d, i) => ({ date: d, label: album.filter.day(i + 1, formatMonthDay(d)) }))
  return { wall, viewer, itemOrder, dayChoices, dates }
}
