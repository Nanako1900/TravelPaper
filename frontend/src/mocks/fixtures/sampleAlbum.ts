/**
 * 示例之旅's 图册: drawn pictures (shapes, never a real photo) on different
 * days and 景点, by 阿树 and 小禾. Among them a RAW without a preview, one
 * whose preview is still being made, one with no day (未归类), one of mine I
 * deleted (restorable), and one of my registrations left unfinished.
 */
import type { AlbumPhoto } from '@/api/album.types'
import { addDays } from '@/lib/time'
import { uuid } from '../ids'
import { SAMPLE } from './sampleTrip'

/** In memory, like the server: the photo plus what the mock keeps besides. */
export interface StoredAlbumPhoto extends AlbumPhoto {
  /** Hue of the drawn picture (fixture photos). */
  hue?: number
  /** The preview never finishes (to see the 生成中 tile). */
  stuck?: boolean
}

export interface AlbumFiles {
  original?: Uint8Array
  /** What /thumb and /preview serve. */
  preview?: { bytes: Uint8Array; type: string }
}

export const ALBUM_QUOTA_BYTES = 20_000_000_000
export const ALBUM_MAX_FILE_BYTES = 100_000_000

interface Seed {
  n: number
  day: number | null
  /** The item's `n` in sampleTrip (its id is uuid(0x200 + n)). */
  item?: number
  by: 'me' | 'he'
  name: string
  mime: AlbumPhoto['mime']
  /** Taken at this local time, or no time. */
  at: string | null
  wide?: boolean
  preview?: AlbumPhoto['preview']
  state?: AlbumPhoto['state']
  stuck?: boolean
}

const SEEDS: Seed[] = [
  { n: 1, day: 0, item: 1, by: 'he', name: 'IMG_1001.HEIC', mime: 'image/heic', at: '14:41', wide: true },
  { n: 2, day: 0, item: 2, by: 'me', name: 'IMG_2001.HEIC', mime: 'image/heic', at: '15:58' },
  { n: 3, day: 0, item: 2, by: 'me', name: 'IMG_2002.HEIC', mime: 'image/heic', at: '16:03', wide: true },
  { n: 4, day: 0, item: 3, by: 'he', name: 'IMG_1004.JPG', mime: 'image/jpeg', at: '17:12', wide: true },
  { n: 5, day: 0, item: 3, by: 'me', name: 'IMG_2005.HEIC', mime: 'image/heic', at: '17:30' },
  { n: 6, day: 0, item: 3, by: 'he', name: '老街的猫.jpg', mime: 'image/jpeg', at: '17:44', wide: true },
  { n: 7, day: 1, item: 5, by: 'me', name: 'IMG_2010.HEIC', mime: 'image/heic', at: '10:20', wide: true },
  { n: 8, day: 1, item: 5, by: 'he', name: 'IMG_1012.JPG', mime: 'image/jpeg', at: '10:48' },
  { n: 9, day: 1, item: 7, by: 'he', name: 'IMG_1020.JPG', mime: 'image/jpeg', at: '14:52' },
  { n: 10, day: 1, item: 7, by: 'he', name: 'IMG_1021.JPG', mime: 'image/jpeg', at: '15:05', wide: true },
  {
    n: 11,
    day: 1,
    by: 'me',
    name: 'DSC_0420.DNG',
    mime: 'image/x-adobe-dng',
    at: '18:30',
    wide: true,
    preview: 'none',
  },
  { n: 12, day: 2, item: 12, by: 'me', name: 'IMG_2031.HEIC', mime: 'image/heic', at: '17:20', wide: true },
  {
    n: 13,
    day: 2,
    item: 12,
    by: 'he',
    name: 'IMG_1033.HEIC',
    mime: 'image/heic',
    at: '17:31',
    preview: 'pending',
    stuck: true,
  },
  { n: 14, day: 3, item: 13, by: 'me', name: 'IMG_2040.HEIC', mime: 'image/heic', at: '09:40', wide: true },
  { n: 15, day: null, by: 'me', name: '截图 地图.png', mime: 'image/png', at: null },
  { n: 16, day: 1, item: 6, by: 'me', name: 'IMG_2015.HEIC', mime: 'image/heic', at: '12:10', state: 'deleted' },
]

/** The trip's zone is UTC+9 all year (Asia/Tokyo). */
function utc(date: string, time: string): string {
  return new Date(`${date}T${time}:00+09:00`).toISOString()
}

function fakeSha(n: number): string {
  return n.toString(16).padStart(2, '0').repeat(32)
}

function photoOf(seed: Seed, start: string, now: Date): StoredAlbumPhoto {
  const date = seed.day === null ? null : addDays(start, seed.day)
  const taken = date && seed.at ? utc(date, seed.at) : null
  const created = new Date(now.getTime() - (40 - seed.n) * 3_600_000).toISOString()
  const member = SAMPLE.members[seed.by]
  const state = seed.state ?? 'ready'
  return {
    id: uuid(0x800 + seed.n),
    book_id: SAMPLE.bookId,
    version: state === 'deleted' ? 2 : 1,
    created_at: created,
    updated_at: created,
    updated_by_member_id: member,
    uploaded_by_member_id: member,
    needs_client_preview: seed.mime === 'image/heic' || seed.mime === 'image/x-adobe-dng',
    filename: seed.name,
    size: 1_800_000 + seed.n * 137_000 + (seed.mime === 'image/x-adobe-dng' ? 22_000_000 : 0),
    sha256: fakeSha(seed.n),
    mime: seed.mime,
    taken_at: taken,
    taken_at_source: taken ? 'embedded' : 'none',
    date,
    item_id: seed.item ? uuid(0x200 + seed.item) : null,
    width: seed.wide ? 4032 : 3024,
    height: seed.wide ? 3024 : 4032,
    preview: seed.preview ?? 'ready',
    state,
    deleted_at: state === 'deleted' ? new Date(now.getTime() - 86_400_000).toISOString() : null,
    hue: (seed.n * 47) % 360,
    stuck: seed.stuck,
  }
}

/** My registration from yesterday that never got its bytes (state=uploading). */
function unfinished(now: Date): StoredAlbumPhoto {
  const created = new Date(now.getTime() - 5 * 3_600_000).toISOString()
  return {
    id: uuid(0x8ff),
    book_id: SAMPLE.bookId,
    version: 1,
    created_at: created,
    updated_at: created,
    updated_by_member_id: SAMPLE.members.me,
    uploaded_by_member_id: SAMPLE.members.me,
    needs_client_preview: true,
    filename: 'IMG_2050.HEIC',
    size: 2_400_000,
    sha256: fakeSha(0x50),
    mime: 'application/octet-stream',
    taken_at: null,
    taken_at_source: 'none',
    date: null,
    item_id: null,
    width: 3024,
    height: 4032,
    preview: 'pending',
    state: 'uploading',
    deleted_at: null,
  }
}

export function buildSampleAlbum(start: string, now: Date): StoredAlbumPhoto[] {
  return [...SEEDS.map((s) => photoOf(s, start, now)), unfinished(now)]
}

/** A drawn landscape for a fixture photo: sky, hills, a sun; landscape or portrait. */
export function albumPictureSvg(photo: StoredAlbumPhoto, longSide: number): Uint8Array {
  const wide = (photo.width ?? 4) >= (photo.height ?? 3)
  const w = wide ? longSide : Math.round((longSide * 3) / 4)
  const h = wide ? Math.round((longSide * 3) / 4) : longSide
  const hue = photo.hue ?? 200
  const svg =
    `<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}" viewBox="0 0 400 400" preserveAspectRatio="none">` +
    `<defs><linearGradient id="s" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="hsl(${hue},55%,72%)"/>` +
    `<stop offset="1" stop-color="hsl(${(hue + 30) % 360},60%,88%)"/></linearGradient></defs>` +
    `<rect width="400" height="400" fill="url(#s)"/>` +
    `<circle cx="${280 - (hue % 120)}" cy="110" r="38" fill="hsl(${(hue + 50) % 360},90%,92%)"/>` +
    `<path d="M0 300 L90 210 L170 270 L260 180 L400 290 L400 400 L0 400 Z" fill="hsl(${(hue + 120) % 360},28%,42%)"/>` +
    `<path d="M0 340 L120 290 L230 330 L330 300 L400 320 L400 400 L0 400 Z" fill="hsl(${(hue + 140) % 360},30%,30%)"/>` +
    `</svg>`
  return new TextEncoder().encode(svg)
}
