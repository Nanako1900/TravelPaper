import { useState } from 'react'
import type { MoveTarget } from '@/api/items'
import type { Item } from '@/api/types'
import { Button } from '@/components/ui'
import { copy } from '@/copy'
import { formatDayLabel } from '@/lib/time'
import { Field, Group } from './formParts'
import { inputClass } from './formStyles'
import { neighbourTarget } from './moves'

const t = copy.itinerary.move

interface Props {
  item: Item
  /** The day's items in display order. */
  dayItems: Item[]
  dates: string[]
  busy: boolean
  onMove: (target: MoveTarget) => void
  onMoveToDay: (date: string) => void
}

/**
 * Reordering without drag-and-drop (product design §5.8): plain buttons for
 * up/down, and a date picker for "挪到另一天". Works with keyboard and touch.
 */
export function ItemMoveControls({ item, dayItems, dates, busy, onMove, onMoveToDay }: Props) {
  const others = dates.filter((d) => d !== item.date)
  const [target, setTarget] = useState(others[0] ?? '')
  const up = neighbourTarget(item, dayItems, 'up')
  const down = neighbourTarget(item, dayItems, 'down')
  return (
    <Group legend={t.heading}>
      <div className="flex gap-2">
        <Button disabled={busy || !up} onClick={() => up && onMove(up)}>
          {t.up}
        </Button>
        <Button disabled={busy || !down} onClick={() => down && onMove(down)}>
          {t.down}
        </Button>
      </div>
      {others.length > 0 && (
        <div className="flex items-end gap-2">
          <div className="min-w-0 flex-1">
            <Field label={t.toDay}>
              {(f) => (
                <select id={f.id} value={target} onChange={(e) => setTarget(e.target.value)} className={inputClass}>
                  {others.map((d) => (
                    <option key={d} value={d}>
                      {formatDayLabel(d)}
                    </option>
                  ))}
                </select>
              )}
            </Field>
          </div>
          <Button disabled={busy || !target} onClick={() => onMoveToDay(target)}>
            {t.go}
          </Button>
        </div>
      )}
    </Group>
  )
}
