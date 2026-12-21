import type { AlbumDestination, AlbumPhoto, AlbumRegister } from '@/api/album.types'
import type { ApiErrorCode } from '@/api/errors'

/**
 * One photo in the upload queue (README "图册"). The steps follow api.md:
 * register → PUT the original → PUT our JPEG preview (whenever the phone can
 * decode the photo) → complete.
 */
export type UploadStatus =
  /** Waiting for a free slot (at most two uploads at a time). */
  | 'queued'
  /** Reading the file: its SHA-256 and, when the browser can decode it, a JPEG preview. */
  | 'preparing'
  | 'registering'
  /** Sending the original; `loaded` of `size` bytes. */
  | 'uploading'
  /** Sending the preview and completing. */
  | 'finishing'
  /** Will try again by itself: see `wait`. */
  | 'waiting'
  | 'done'
  /** Already in the album (I sent these bytes before), or I deleted it: nothing sent. */
  | 'skipped'
  /** Stopped; `error` says why, `retryable` whether 重试 can help. */
  | 'failed'
  /** Known from an earlier visit, but the file itself is gone: pick it again to go on. */
  | 'needsFile'

export type WaitReason = 'offline' | 'network' | 'busy' | 'reservation'

export interface UploadError {
  code: ApiErrorCode
  /** album_full / payload_too_large: bytes. */
  limit?: number
  used?: number
  size?: number
}

export interface UploadItem {
  key: string
  bookId: string
  /** The member who queued it (book.me): another person on this phone never sees it. */
  owner: string
  file: File | null
  name: string
  size: number
  destination: AlbumDestination
  status: UploadStatus
  loaded: number
  sha256?: string
  /** The registration, once there is one (reused on every retry). */
  photo?: AlbumPhoto
  /** From an earlier visit: the registration it had (the server still lists it under state=uploading). */
  savedPhotoId?: string
  contentSent?: boolean
  wait?: { reason: WaitReason; until: number | null }
  error?: UploadError
  retryable?: boolean
  /** Skipped because I had deleted the same photo (it can be restored). */
  wasDeleted?: boolean
  attempts: number
}

export interface PreparedPreview {
  /** The JPEG to send. */
  blob: Blob
  /** The photo's own size as the browser shows it (upright): only for the placeholder box. */
  width: number
  height: number
}

/** What the queue does to the outside world; tests pass fakes. */
export interface UploadDeps {
  hash: (file: File, signal: AbortSignal) => Promise<string>
  /** null when this browser cannot decode the file (RAW, or HEIC outside Safari). */
  makePreview: (file: File) => Promise<PreparedPreview | null>
  register: (bookId: string, body: AlbumRegister) => Promise<{ photo: AlbumPhoto; existing: boolean }>
  putContent: (
    bookId: string,
    id: string,
    file: File,
    onProgress: (loaded: number) => void,
    signal: AbortSignal,
  ) => Promise<void>
  putPreview: (bookId: string, id: string, jpeg: Blob, signal: AbortSignal) => Promise<void>
  complete: (bookId: string, id: string) => Promise<AlbumPhoto>
  /** Cancel an unfinished registration (DELETE, 204). */
  cancel: (bookId: string, photo: AlbumPhoto) => Promise<void>
  online: () => boolean
  now: () => number
  /** Run `fn` after `ms`; returns a function that cancels it. */
  later: (fn: () => void, ms: number) => () => void
  /** A photo finished, or a registration went away: refresh the album. */
  changed: (bookId: string) => void
}
