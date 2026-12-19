import type { Book } from '@/api/types'
import { Button, LegConnector } from '@/components/ui'
import { copy } from '@/copy'
import type { Gap } from './routeSequence'

const t = copy.route

interface Props {
  gap: Gap
  book: Book
  /** "A → B", for the edit button's accessible name. */
  label: string
  mapsUrl: string | null
  readOnly: boolean
  onEdit: () => void
}

/** The dashed connector between two stops, with its edit button; or "加一段怎么走" when nothing is written yet. */
export function LegGap({ gap, book, label, mapsUrl, readOnly, onEdit }: Props) {
  const { leg } = gap
  if (!leg) {
    if (readOnly)
      return <span aria-hidden="true" className="ml-[25px] block h-6 border-l-2 border-dashed border-line" />
    return (
      <div className="flex items-center gap-3 pl-[25px]">
        <span aria-hidden="true" className="h-10 w-0 flex-none border-l-2 border-dashed border-line" />
        <Button variant="link" aria-label={t.addLegFor(label)} onClick={onEdit}>
          {t.addLeg}
        </Button>
      </div>
    )
  }
  return (
    <div role="group" aria-label={label} className="flex flex-col">
      <LegConnector
        leg={{ ...leg, maps_url: mapsUrl }}
        book={book}
        action={
          !readOnly && (
            <Button variant="link" className="text-secondary" aria-label={t.editLegFor(label)} onClick={onEdit}>
              {t.editLeg}
            </Button>
          )
        }
      />
    </div>
  )
}
