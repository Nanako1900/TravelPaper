import type { Booking, DayCheck, Item, Member } from '@/api/types'
import { Card, StatusTag, TimelineRow } from '@/components/ui'
import { copy } from '@/copy'
import { cn } from '@/lib/cn'
import { formatDayLabel } from '@/lib/time'
import { itemTags } from './itemTags'

const t = copy.itinerary

interface Props {
  date: string
  items: Item[]
  checks: DayCheck[]
  bookings: Booking[]
  me: string
  members: Member[]
  selectedId: string | null
  onOpen: (item: Item) => void
}

function CheckHint({ check }: { check: DayCheck }) {
  const words = t.checks[check.kind] as ((m: number | null) => string) | undefined
  if (!words) return null // a kind this build does not know yet
  return (
    <p className="m-0 rounded-control bg-attention-faint px-3 py-2.5 text-secondary text-attention">
      {words(check.minutes)}
    </p>
  )
}

/** The day as a timeline. Each row opens the editor; check hints sit under the item they are about. */
export function DayTimeline({ date, items, checks, bookings, me, members, selectedId, onOpen }: Props) {
  const ids = new Set(items.map((i) => i.id))
  const dayChecks = checks.filter((c) => !c.item_id || !ids.has(c.item_id))
  return (
    <Card padding="none" className="px-4">
      {dayChecks.length > 0 && (
        <div className="flex flex-col gap-2 pt-3">
          {dayChecks.map((c, i) => (
            <CheckHint key={`${c.kind}-${i}`} check={c} />
          ))}
        </div>
      )}
      <ul aria-label={t.timelineLabel(formatDayLabel(date))} className="m-0 list-none p-0">
        {items.map((item) => {
          const booking = bookings.find((b) => b.id === item.booking_id || b.item_id === item.id)
          const tags = itemTags(item, booking, me, members)
          const own = checks.filter((c) => c.item_id === item.id)
          return (
            <li
              key={item.id}
              className={cn(
                'border-b border-divider last:border-b-0',
                selectedId === item.id && '-mx-4 bg-accent-soft px-4',
              )}
            >
              <TimelineRow
                time={item.time}
                title={item.title}
                note={item.note}
                onOpen={() => onOpen(item)}
                tags={
                  tags.length > 0
                    ? tags.map((tag) => (
                        <StatusTag key={tag.text} tone={tag.tone}>
                          {tag.text}
                        </StatusTag>
                      ))
                    : undefined
                }
              />
              {own.length > 0 && (
                <div className="flex flex-col gap-2 pb-3">
                  {own.map((c, i) => (
                    <CheckHint key={`${c.kind}-${i}`} check={c} />
                  ))}
                </div>
              )}
            </li>
          )
        })}
      </ul>
    </Card>
  )
}
