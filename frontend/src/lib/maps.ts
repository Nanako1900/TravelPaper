import type { LegMode, Place } from '@/api/types'

/**
 * Google Maps links, built with the documented Maps URLs scheme
 * (https://developers.google.com/maps/documentation/urls/get-started):
 *   search:     https://www.google.com/maps/search/?api=1&query=…
 *   directions: https://www.google.com/maps/dir/?api=1&origin=…&destination=…&travelmode=…&waypoints=a|b
 *
 * Every user-supplied value goes through encodeURIComponent, so spaces, `&`,
 * `#`, `?`, `|`, `/`, newlines and non-Latin text cannot break the URL or add
 * parameters. We only build links (product design §5.4); nothing is queried.
 */

const SEARCH = 'https://www.google.com/maps/search/?api=1'
const DIR = 'https://www.google.com/maps/dir/?api=1'

/** The Maps URLs scheme allows at most 9 waypoints on desktop (3 on some phones). */
export const MAX_WAYPOINTS = 9

export type TravelMode = 'driving' | 'walking' | 'bicycling' | 'transit'

type PlaceLike = Pick<Place, 'name' | 'address'>

const enc = encodeURIComponent

function param(name: string, value: string): string {
  return `&${name}=${enc(value)}`
}

/** What we hand to Google as a place: "name address" when there is an address, else the name. */
export function placeQuery(place: PlaceLike): string {
  const name = place.name.trim()
  const address = place.address?.trim() ?? ''
  return [name, address].filter(Boolean).join(' ')
}

/** Search for a place by name (and address). */
export function searchUrl(query: string): string {
  return `${SEARCH}${param('query', query.trim())}`
}

export interface DirectionsInput {
  /** Omit to start from the user's current location. */
  origin?: string
  destination: string
  travelmode?: TravelMode
  /** Intermediate stops. Google ignores them for `transit`, so do not mix the two. */
  waypoints?: string[]
}

/** Directions to `destination`. Without `travelmode`, Google picks. */
export function directionsUrl({ origin, destination, travelmode, waypoints }: DirectionsInput): string {
  let url = DIR
  if (origin?.trim()) url += param('origin', origin.trim())
  url += param('destination', destination.trim())
  if (travelmode) url += param('travelmode', travelmode)
  const stops = (waypoints ?? []).map((w) => w.trim()).filter(Boolean)
  // `|` separates waypoints; it is encoded (%7C) together with each value.
  if (stops.length > 0) url += param('waypoints', stops.slice(0, MAX_WAYPOINTS).join('|'))
  return url
}

/** "导航": from where you are now to the place, by public transport (product design §5.4). */
export function navigateUrl(place: PlaceLike): string {
  return directionsUrl({ destination: placeQuery(place), travelmode: 'transit' })
}

/**
 * "在地图上看这一天": the day's places in order as one route. Multi-stop routes
 * do not support transit, so no travel mode is set — the link is for seeing
 * where things are and in which order. Returns null with fewer than two places.
 */
export function dayRouteUrl(places: PlaceLike[]): string | null {
  const stops = places.map(placeQuery).filter(Boolean)
  if (stops.length < 2) return null
  const origin = stops[0] as string
  const destination = stops[stops.length - 1] as string
  return directionsUrl({ origin, destination, waypoints: stops.slice(1, -1) })
}

const LEG_TRAVEL_MODE: Record<LegMode, TravelMode> = {
  walk: 'walking',
  subway: 'transit',
  jr: 'transit',
  shinkansen: 'transit',
  bus: 'transit',
  taxi: 'driving',
  other: 'transit',
}

/** "看这一段": one leg, from one place to the next, in the leg's mode. */
export function legUrl(from: PlaceLike, to: PlaceLike, mode: LegMode): string {
  return directionsUrl({ origin: placeQuery(from), destination: placeQuery(to), travelmode: LEG_TRAVEL_MODE[mode] })
}

/** Only http(s) URLs are ever rendered as links (AGENTS.md 红线 7). */
export function safeHttpUrl(raw: string | null | undefined): string | null {
  if (!raw) return null
  try {
    const url = new URL(raw.trim())
    return url.protocol === 'https:' || url.protocol === 'http:' ? url.toString() : null
  } catch {
    return null
  }
}

const GOOGLE_HOST = /^(?:(?:www|maps)\.)?google\.(?:com|[a-z]{2})(?:\.[a-z]{2})?$/i

/** A pasted Google Maps link: google.…/maps…, maps.google.…, maps.app.goo.gl/…, goo.gl/maps/…. */
export function isGoogleMapsUrl(raw: string): boolean {
  const safe = safeHttpUrl(raw)
  if (!safe) return false
  const { hostname, pathname } = new URL(safe)
  const host = hostname.toLowerCase()
  if (host === 'maps.app.goo.gl') return true
  if (host === 'goo.gl') return pathname.startsWith('/maps')
  if (!GOOGLE_HOST.test(host)) return false
  return host.startsWith('maps.') || pathname.startsWith('/maps')
}
