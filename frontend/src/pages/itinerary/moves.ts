import type { MoveTarget } from '@/api/items'
import type { Item } from '@/api/types'

/** Where `item` lands one step up or down: "after" the item before its new position (null = first). */
export function neighbourTarget(item: Item, dayItems: Item[], dir: 'up' | 'down'): MoveTarget | null {
  const i = dayItems.findIndex((x) => x.id === item.id)
  if (i < 0) return null
  if (dir === 'up') {
    if (i === 0) return null
    return { date: item.date, after_item_id: dayItems[i - 2]?.id ?? null }
  }
  const next = dayItems[i + 1]
  return next ? { date: item.date, after_item_id: next.id } : null
}
