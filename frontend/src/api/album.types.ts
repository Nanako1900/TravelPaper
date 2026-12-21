/**
 * 共享图册 (openapi 0.10.0, milestone 8), written by hand from the contract:
 * `AlbumPhoto`, `AlbumSummary`, `AlbumRegister`, `AlbumDestination`, … in
 * docs/contract/openapi.yaml. When schema.gen.ts is regenerated from 0.10.0,
 * make these aliases of `components['schemas'][…]` (or add them to
 * types.contract.ts).
 */
import type { DateString, Id, Timestamp } from './types'

export type AlbumMime =
  | 'image/jpeg'
  | 'image/heic'
  | 'image/heif'
  | 'image/png'
  | 'image/webp'
  | 'image/gif'
  | 'image/tiff'
  | 'image/x-adobe-dng'
  | 'application/octet-stream'

export type AlbumPreviewState = 'pending' | 'ready' | 'none'
export type AlbumPhotoState = 'uploading' | 'ready' | 'deleted'

export interface AlbumPhoto {
  id: Id
  book_id: Id
  version: number
  created_at: Timestamp
  updated_at: Timestamp
  updated_by_member_id: Id
  uploaded_by_member_id: Id
  /** The server guesses it cannot decode this one: send a JPEG preview (we send one whenever we can). */
  needs_client_preview: boolean
  filename: string
  size: number
  sha256: string
  /** By content; `application/octet-stream` while uploading or when unknown (RAW). */
  mime: AlbumMime
  taken_at: Timestamp | null
  taken_at_source: 'embedded' | 'client' | 'none'
  date: DateString | null
  item_id: Id | null
  /** Only for the placeholder box: not the original's resolution. */
  width: number | null
  height: number | null
  preview: AlbumPreviewState
  state: AlbumPhotoState
  deleted_at: Timestamp | null
}

export interface AlbumSummary {
  total: number
  unsorted: number
  by_date: { date: DateString; count: number }[]
  by_item: { item_id: Id; count: number }[]
  by_member: { member_id: Id; count: number }[]
  used_bytes: number
  quota_bytes: number
  max_file_bytes: number
}

export interface AlbumPhotoList {
  items: AlbumPhoto[]
  next_cursor: string | null
}

/** POST /album/photos. `item_id` decides the date; width/height go together. */
export interface AlbumRegister {
  filename: string
  size: number
  sha256: string
  taken_at?: Timestamp
  date?: DateString
  item_id?: Id
  declared_mime?: string
  width?: number
  height?: number
}

/** Where a photo belongs. Only `date`: no 景点; `date: null` and no item: 未归类. */
export interface AlbumDestination {
  date?: DateString | null
  item_id?: Id | null
}

export interface AlbumVersionRef {
  id: Id
  version: number
}

export interface AlbumTicket {
  selection: string
  expires_at: Timestamp
}

/** The list filters (openapi AlbumDate … AlbumWithoutItem); also the ZIP's. */
export interface AlbumFilter {
  date?: DateString
  item_id?: Id
  member_id?: Id
  unsorted?: boolean
  without_item?: boolean
}
