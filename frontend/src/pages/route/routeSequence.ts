import type { Item, Leg, Place } from '@/api/types'
import { isCompleteMapsUrl, legUrl, safeHttpUrl } from '@/lib/maps'

/** The space between two stops of a day. `null` ends mean that night's stay (data-model.md Leg). */
export interface Gap {
  key: string
  from: Item | null
  to: Item | null
  leg: Leg | null
}

export interface RouteLayout {
  /** From where you slept to the first item. */
  start: Gap | null
  /** One per pair of neighbouring items. */
  between: Gap[]
  /** From the last item back to tonight's stay. */
  end: Gap | null
}

function findLeg(legs: Leg[], from: Item | null, to: Item | null): Leg | null {
  return legs.find((l) => l.from_item_id === (from?.id ?? null) && l.to_item_id === (to?.id ?? null)) ?? null
}

/**
 * The day as stops and the gaps between them. The first and last gaps only
 * exist when there is a stay to come from / go back to, or a leg already says so.
 */
export function buildRoute(
  items: Item[],
  legs: Leg[],
  stays: { morning: string | null; night: string | null },
): RouteLayout {
  if (items.length === 0) return { start: null, between: [], end: null }
  const first = items[0] as Item
  const last = items[items.length - 1] as Item
  const startLeg = findLeg(legs, null, first)
  const endLeg = findLeg(legs, last, null)
  return {
    start: startLeg || stays.morning ? { key: `stay-${first.id}`, from: null, to: first, leg: startLeg } : null,
    between: items.slice(1).map((to, i) => {
      const from = items[i] as Item
      return { key: `${from.id}-${to.id}`, from, to, leg: findLeg(legs, from, to) }
    }),
    end: endLeg || stays.night ? { key: `${last.id}-stay`, from: last, to: null, leg: endLeg } : null,
  }
}

type PlaceLike = Pick<Place, 'name' | 'address'>

/**
 * "看这一段": the leg's own link when it is safe and complete (has origin and
 * destination), else one built from the two ends' places; null when neither
 * end is known, so no empty directions form is ever linked.
 */
export function gapMapsUrl(gap: Gap, stayPlace: { morning: PlaceLike | null; night: PlaceLike | null }): string | null {
  const own = gap.leg?.maps_url
  if (isCompleteMapsUrl(own, true)) return safeHttpUrl(own)
  const from = gap.from ? gap.from.place : stayPlace.morning
  const to = gap.to ? gap.to.place : stayPlace.night
  if (!from || !to || !gap.leg) return null
  return legUrl(from, to, gap.leg.mode)
}

/** Places of the day in order, for "在地图上看这一天". */
export function dayPlaces(items: Item[]): PlaceLike[] {
  return items.flatMap((i) => (i.place ? [i.place] : []))
}
