import { z } from 'zod'
import type { ItemFields, ItemPatch } from '@/api/items'
import type { Item, ItemTime, ItemType } from '@/api/types'
import { copy } from '@/copy'
import { sameFields, sameValue } from '@/lib/equal'
import { isGoogleMapsUrl } from '@/lib/maps'

const t = copy.itinerary.editor

export const ITEM_TYPES: ItemType[] = ['sight', 'food', 'transport', 'stay', 'shop', 'other']
export const TIME_KINDS = ['exact', 'range', 'period', 'none'] as const
export type TimeKind = (typeof TIME_KINDS)[number]

const CLOCK = /^([01]\d|2[0-3]):[0-5]\d$/

/** Validation for the item editor (react-hook-form + zod, like DevLoginForm). */
export const itemSchema = z
  .object({
    title: z.string().trim(),
    type: z.enum(['transport', 'stay', 'food', 'sight', 'shop', 'other']),
    timeKind: z.enum(TIME_KINDS),
    start: z.string(),
    end: z.string(),
    label: z.string().trim(),
    note: z.string(),
    placeName: z.string().trim(),
    placeAddress: z.string().trim(),
    placeUrl: z.string().trim(),
    participants: z.array(z.string()),
    needsBooking: z.boolean(),
    highlight: z.boolean(),
  })
  // All checks in one pass, so every problem shows at once (zod skips
  // refinements when a field-level rule has already failed).
  .superRefine((v, ctx) => {
    const issue = (path: string, message: string) => ctx.addIssue({ code: 'custom', path: [path], message })
    if (!v.title) issue('title', t.titleRequired)
    if (v.title.length > 80) issue('title', t.titleTooLong)
    if ((v.timeKind === 'exact' || v.timeKind === 'range') && !CLOCK.test(v.start)) issue('start', t.timeRequired)
    if (v.timeKind === 'range' && !CLOCK.test(v.end)) issue('end', t.endRequired)
    if (v.timeKind === 'period' && !v.label) issue('label', t.periodRequired)
    if (v.timeKind === 'period' && v.label.length > 10) issue('label', t.periodTooLong)
    if (v.note.length > 2000) issue('note', t.noteTooLong)
    if (!v.placeName && (v.placeAddress || v.placeUrl)) issue('placeName', t.placeNameRequired)
    if (v.placeName.length > 120) issue('placeName', t.placeNameTooLong)
    if (v.placeUrl && !isGoogleMapsUrl(v.placeUrl)) issue('placeUrl', t.placeLinkInvalid)
    if (v.participants.length === 0) issue('participants', t.whoRequired)
  })

export type ItemFormValues = z.infer<typeof itemSchema>

/** Form values for an existing item, or blank ones for a new item. */
export function toFormValues(item: Item | null, activeMemberIds: string[]): ItemFormValues {
  const time = item?.time ?? { kind: 'none' as const }
  return {
    title: item?.title ?? '',
    type: item?.type ?? 'sight',
    timeKind: time.kind,
    start: time.kind === 'exact' || time.kind === 'range' ? time.start : '',
    end: time.kind === 'range' ? time.end : '',
    label: time.kind === 'period' ? time.label : '',
    note: item?.note ?? '',
    placeName: item?.place?.name ?? '',
    placeAddress: item?.place?.address ?? '',
    placeUrl: item?.place?.maps_url ?? '',
    participants: item && item.participant_ids.length > 0 ? [...item.participant_ids] : [...activeMemberIds],
    needsBooking: item?.needs_booking ?? false,
    highlight: item?.highlight ?? false,
  }
}

function toTime(v: ItemFormValues): ItemTime {
  switch (v.timeKind) {
    case 'exact':
      return { kind: 'exact', start: v.start }
    case 'range':
      return { kind: 'range', start: v.start, end: v.end }
    case 'period':
      return { kind: 'period', label: v.label }
    case 'none':
      return { kind: 'none' }
  }
}

/** The editable fields as the API wants them. Everyone ticked = `[]` (everyone, incl. people who join later). */
export function toItemFields(v: ItemFormValues, activeMemberIds: string[]): ItemFields {
  const everyone = activeMemberIds.every((id) => v.participants.includes(id))
  return {
    title: v.title.trim(),
    type: v.type,
    time: toTime(v),
    note: v.note.trim() || null,
    place: v.placeName ? { name: v.placeName, address: v.placeAddress || null, maps_url: v.placeUrl || null } : null,
    participant_ids: everyone ? [] : activeMemberIds.filter((id) => v.participants.includes(id)),
    needs_booking: v.needsBooking,
    highlight: v.highlight,
  }
}

/** What someone can change in an item that the form shows, or that a new type clears. */
const CONTENT = [
  'title',
  'type',
  'time',
  'note',
  'place',
  'participant_ids',
  'needs_booking',
  'highlight',
  'transport',
  'stay',
] as const satisfies readonly (keyof Item)[]

/** Nobody changed what the form is about: the item was only moved, or got a file or a picture. */
export const sameContent = (a: Item, b: Item): boolean => sameFields(a, b, CONTENT)

/** The place's parts are fields of their own in the form: the ones I did not touch stay as they are in `on`. */
function mergePlace(on: Item['place'], mine: Item['place'], was: Item['place']): Item['place'] {
  if (!on || !mine) return mine
  const { name, address, maps_url } = mine
  return {
    name: name === was?.name ? on.name : name,
    address: address === (was?.address ?? null) ? on.address : address,
    maps_url: maps_url === (was?.maps_url ?? null) ? on.maps_url : maps_url,
  }
}

/**
 * Only the fields I changed — a merge patch onto `on`, the item as it is now.
 * `was` is what the form was filled with, so what someone else changed in `on`
 * meanwhile stays. Compared by value: the server's key order is not a change.
 * A new type clears transport or stay details that only the old type could have.
 */
export function diffItem(on: Item, mine: ItemFields, was: ItemFields = on): ItemPatch {
  const patch: Record<string, unknown> = {}
  for (const [k, value] of Object.entries(mine)) {
    if (!sameValue(was[k as keyof ItemFields] ?? null, value)) patch[k] = value
  }
  if (patch.place) patch.place = mergePlace(on.place, mine.place, was.place)
  if (patch.type !== undefined) {
    if (mine.type !== 'transport' && on.transport) patch.transport = null
    if (mine.type !== 'stay' && on.stay) patch.stay = null
  }
  return patch as ItemPatch
}
