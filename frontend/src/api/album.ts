import { infiniteQueryOptions, useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type {
  AlbumDestination,
  AlbumFilter,
  AlbumPhoto,
  AlbumPhotoList,
  AlbumRegister,
  AlbumSummary,
  AlbumTicket,
} from './album.types'
import { apiUrl, getAllPages, getJson, PAGE_LIMIT, request, sessionCsrfToken } from './client'
import { ApiError, parseErrorEnvelope } from './errors'
import { keys } from './keys'

const enc = encodeURIComponent
const albumPath = (bookId: string) => `/books/${enc(bookId)}/album`
const photoPath = (bookId: string, id: string) => `${albumPath(bookId)}/photos/${enc(id)}`

/** The filter as query parameters (and as a stable query key). */
export function filterQuery(filter: AlbumFilter): Record<string, string> {
  const q: Record<string, string> = {}
  if (filter.date) q.date = filter.date
  if (filter.item_id) q.item_id = filter.item_id
  if (filter.member_id) q.member_id = filter.member_id
  if (filter.unsorted) q.unsorted = 'true'
  if (filter.without_item) q.without_item = 'true'
  return q
}

// --- Reads -----------------------------------------------------------------------

export const albumSummaryQuery = (bookId: string) => ({
  queryKey: keys.albumSummary(bookId),
  queryFn: ({ signal }: { signal?: AbortSignal }) => getJson<AlbumSummary>(albumPath(bookId), { signal }),
})

/** GET /album: counts by day, 景点 and person, and the two limits. */
export function useAlbumSummary(bookId: string, enabled = true) {
  return useQuery({ ...albumSummaryQuery(bookId), enabled })
}

/** GET /album/photos, ready ones for a filter, 100 at a time, in the server's order (day, taken, registered). */
export const albumPhotosQuery = (bookId: string, filter: AlbumFilter) => {
  const query = filterQuery(filter)
  return infiniteQueryOptions({
    queryKey: keys.albumPhotos(bookId, query),
    queryFn: ({ signal, pageParam }) =>
      getJson<AlbumPhotoList>(`${albumPath(bookId)}/photos`, {
        signal,
        query: { ...query, limit: PAGE_LIMIT, cursor: pageParam ?? undefined },
      }),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.next_cursor,
  })
}

export function useAlbumPhotos(bookId: string, filter: AlbumFilter) {
  return useInfiniteQuery(albumPhotosQuery(bookId, filter))
}

/** My unfinished registrations, or my deleted photos still in their 30 days. */
export function useMyAlbumPhotos(bookId: string, state: 'uploading' | 'deleted', enabled = true) {
  return useQuery({
    queryKey: keys.albumMine(bookId, state),
    queryFn: ({ signal }) => getAllPages<AlbumPhoto>(`${albumPath(bookId)}/photos`, { signal, query: { state } }),
    enabled,
  })
}

export const albumThumbUrl = (bookId: string, id: string) => apiUrl(`${photoPath(bookId, id)}/thumb`)
export const albumPreviewUrl = (bookId: string, id: string) => apiUrl(`${photoPath(bookId, id)}/preview`)
export const albumOriginalUrl = (bookId: string, id: string) => apiUrl(`${photoPath(bookId, id)}/original`)

// --- Upload: register, bytes, preview, complete --------------------------------------

/** POST /album/photos. 201: new; 200: I registered these bytes before (`existing`). */
export async function registerAlbumPhoto(bookId: string, body: AlbumRegister) {
  const res = await request<AlbumPhoto>(`${albumPath(bookId)}/photos`, { method: 'POST', body })
  return { photo: res.data, existing: res.status === 200 }
}

export interface PutRequest {
  url: string
  body: Blob
  contentType: string
  headers: Record<string, string>
  onProgress?: (loaded: number, total: number) => void
  signal?: AbortSignal
}

export type PutTransport = (req: PutRequest) => Promise<{ status: number; body: string; retryAfter: string | null }>

/** XMLHttpRequest, because fetch cannot report upload progress. The bytes go as they are. */
const xhrPut: PutTransport = (req) =>
  new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('PUT', req.url)
    xhr.withCredentials = true
    xhr.setRequestHeader('Content-Type', req.contentType)
    for (const [k, v] of Object.entries(req.headers)) xhr.setRequestHeader(k, v)
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) req.onProgress?.(e.loaded, e.total)
    }
    xhr.onload = () =>
      resolve({ status: xhr.status, body: xhr.responseText, retryAfter: xhr.getResponseHeader('Retry-After') })
    xhr.onerror = () => reject(new ApiError(0, 'network', 'network error'))
    xhr.ontimeout = () => reject(new ApiError(0, 'network', 'network error'))
    xhr.onabort = () => reject(new DOMException('aborted', 'AbortError'))
    if (req.signal?.aborted) {
      reject(new DOMException('aborted', 'AbortError'))
      return
    }
    req.signal?.addEventListener('abort', () => xhr.abort())
    xhr.send(req.body)
  })

let putTransport: PutTransport = xhrPut

/** Tests only: jsdom's XMLHttpRequest goes around MSW (features/album/testUtils.ts). */
export function setAlbumPutTransport(next: PutTransport | null): void {
  putTransport = next ?? xhrPut
}

async function putBytes(path: string, body: Blob, contentType: string, opts: Partial<PutRequest> = {}) {
  const headers: Record<string, string> = { Accept: 'application/json' }
  const token = await sessionCsrfToken()
  if (token) headers['X-TP-CSRF'] = token
  const res = await putTransport({ ...opts, url: apiUrl(path), body, contentType, headers })
  if (res.status >= 200 && res.status < 300) return
  let parsed: unknown = null
  try {
    parsed = res.body ? (JSON.parse(res.body) as unknown) : null
  } catch {
    parsed = null
  }
  const err = parseErrorEnvelope(res.status, parsed)
  const retryAfter = Number(res.retryAfter)
  if (retryAfter > 0) err.details.retry_after = retryAfter
  throw err
}

/** PUT …/content: the original, byte for byte (never re-encoded). */
export function putAlbumContent(
  bookId: string,
  id: string,
  file: Blob,
  onProgress?: (loaded: number, total: number) => void,
  signal?: AbortSignal,
) {
  return putBytes(`${photoPath(bookId, id)}/content`, file, 'application/octet-stream', { onProgress, signal })
}

/** PUT …/preview: our JPEG (long side ≤ 2048, ≤ 8 MiB). */
export function putAlbumPreview(bookId: string, id: string, jpeg: Blob, signal?: AbortSignal) {
  return putBytes(`${photoPath(bookId, id)}/preview`, jpeg, 'image/jpeg', { signal })
}

export async function completeAlbumPhoto(bookId: string, id: string) {
  return (await request<AlbumPhoto>(`${photoPath(bookId, id)}/complete`, { method: 'POST', body: {} })).data
}

/** DELETE an unfinished registration (204) or a ready photo (its deleted record). */
export async function deleteAlbumPhoto(bookId: string, photo: { id: string; version: number }) {
  return (await request<AlbumPhoto | null>(photoPath(bookId, photo.id), { method: 'DELETE', ifMatch: photo.version }))
    .data
}

// --- Organise -------------------------------------------------------------------------

const refs = (photos: AlbumPhoto[]) => photos.map((p) => ({ id: p.id, version: p.version }))

export async function moveAlbumPhotos(bookId: string, photos: AlbumPhoto[], destination: AlbumDestination) {
  const body = { photos: refs(photos), destination }
  return (await request<{ items: AlbumPhoto[] }>(`${albumPath(bookId)}/photos/move`, { method: 'POST', body })).data
}

export async function deleteAlbumPhotos(bookId: string, photos: AlbumPhoto[]) {
  const body = { photos: refs(photos) }
  return (await request<{ items: AlbumPhoto[] }>(`${albumPath(bookId)}/photos/delete`, { method: 'POST', body })).data
}

export async function restoreAlbumPhotos(bookId: string, photos: AlbumPhoto[]) {
  const body = { photos: refs(photos) }
  return (await request<{ items: AlbumPhoto[] }>(`${albumPath(bookId)}/photos/restore`, { method: 'POST', body })).data
}

export type AlbumWrite =
  | { kind: 'move'; photos: AlbumPhoto[]; destination: AlbumDestination }
  | { kind: 'delete'; photos: AlbumPhoto[] }
  | { kind: 'restore'; photos: AlbumPhoto[] }

/** Move, delete or restore several photos at once (atomic, ≤ 200 each). Refreshes the whole album. */
export function useAlbumWrite(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (w: AlbumWrite): Promise<AlbumPhoto[]> => {
      const out: AlbumPhoto[] = []
      for (let i = 0; i < w.photos.length; i += 200) {
        const part = w.photos.slice(i, i + 200)
        const res =
          w.kind === 'move'
            ? await moveAlbumPhotos(bookId, part, w.destination)
            : w.kind === 'delete'
              ? await deleteAlbumPhotos(bookId, part)
              : await restoreAlbumPhotos(bookId, part)
        out.push(...res.items)
      }
      return out
    },
    onSettled: () => qc.invalidateQueries({ queryKey: keys.album(bookId) }),
  })
}

// --- Download -------------------------------------------------------------------------

/** POST /album/downloads: a five-minute, single-use ticket for exactly these photos. */
export async function createAlbumDownload(bookId: string, ids: string[]) {
  return (await request<AlbumTicket>(`${albumPath(bookId)}/downloads`, { method: 'POST', body: { ids } })).data
}

/** GET /album/download: the whole book (no filter), a filter, or a ticket. */
export function albumZipUrl(bookId: string, by: { filter?: AlbumFilter; selection?: string }): string {
  const query = by.selection ? { selection: by.selection } : filterQuery(by.filter ?? {})
  return apiUrl(`${albumPath(bookId)}/download`, query)
}

/**
 * HEAD the ZIP before the browser goes to it: a HEAD does not use up a
 * ticket, and a refusal (409 download_in_progress, 429, 404) is then shown in
 * words instead of as a JSON page in place of the app.
 */
export async function checkAlbumZip(url: string): Promise<void> {
  let res: Response
  try {
    res = await fetch(url, { method: 'HEAD', credentials: 'same-origin' })
  } catch {
    throw new ApiError(0, 'network', 'network error')
  }
  if (res.ok) return
  // A HEAD has no body: name the error by its status.
  const byStatus: Record<number, ApiError['code']> = {
    404: 'not_found',
    409: 'download_in_progress',
    429: 'album_busy',
    401: 'unauthenticated',
  }
  throw new ApiError(res.status, byStatus[res.status] ?? 'unknown', `http ${res.status}`)
}
