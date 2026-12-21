import type { AlbumPhoto } from '@/api/album.types'
import { album } from '@/copy/album'
import type { AlbumView, DayGroup } from './grouping'
import { PhotoTile } from './PhotoTile'

export interface WallNames {
  /** 第2天 · 3/4 周二, or the bare date outside the trip. */
  day: (date: string) => string
  /** The item's title; null when the item is gone. */
  place: (itemId: string) => string | null
}

interface Props {
  bookId: string
  groups: DayGroup[]
  view: AlbumView
  names: WallNames
  selecting: boolean
  selected: Set<string>
  onOpen: (photo: AlbumPhoto) => void
  onToggle: (photo: AlbumPhoto) => void
  /** Hide the day headings (the page shows one day or one 景点 already). */
  flat?: boolean
}

function Grid(props: Omit<Props, 'groups' | 'view' | 'names' | 'flat'> & { photos: AlbumPhoto[] }) {
  const { photos, selected, ...rest } = props
  return (
    <ul className="m-0 grid list-none grid-cols-3 gap-0.5 p-0">
      {photos.map((p) => (
        <PhotoTile key={p.id} photo={p} selected={selected.has(p.id)} {...rest} />
      ))}
    </ul>
  )
}

/**
 * The photos by day (未归类 last), and by 景点 inside each day when `view` is
 * `place`. Square tiles three across, edge to edge like the phone's own album.
 */
export function PhotoWall({ groups, view, names, flat = false, ...rest }: Props) {
  return (
    <div className="flex flex-col gap-5">
      {groups.map((g) => {
        const title = g.date ? names.day(g.date) : album.group.unsorted
        return (
          <section key={g.date ?? 'unsorted'} aria-label={title} className="flex flex-col gap-2">
            {!flat && (
              <h2 className="m-0 flex items-baseline justify-between px-page text-section font-bold">
                {title}
                <span className="text-secondary font-normal text-ink-3">{album.count(g.photos.length)}</span>
              </h2>
            )}
            {view === 'place' && g.date ? (
              g.places.map((pl) => {
                const place = pl.itemId ? (names.place(pl.itemId) ?? album.group.goneItem) : album.group.noPlace
                return (
                  <div key={pl.itemId ?? 'none'} className="flex flex-col gap-1.5">
                    <h3 className="m-0 flex items-baseline justify-between px-page text-body font-semibold text-ink-2">
                      {place}
                      <span className="text-secondary font-normal text-ink-3">{album.count(pl.photos.length)}</span>
                    </h3>
                    <Grid photos={pl.photos} {...rest} />
                  </div>
                )
              })
            ) : (
              <Grid photos={g.photos} {...rest} />
            )}
          </section>
        )
      })}
    </div>
  )
}
