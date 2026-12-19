import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { ExportFormat, PublicBook, SharePatch, ShareSettings } from './book.types'
import { API_BASE, getJson, request } from './client'
import { ApiError, parseErrorEnvelope } from './errors'
import { keys } from './keys'
import type { Attachment } from './types'

const enc = encodeURIComponent
const sharePath = (bookId: string) => `/books/${enc(bookId)}/share`

/** GET /books/{id}/share */
export function useShare(bookId: string) {
  return useQuery({
    queryKey: keys.share(bookId),
    queryFn: ({ signal }) => getJson<ShareSettings>(sharePath(bookId), { signal }),
  })
}

export interface ShareWrite {
  /** The settings as the user saw them; their version goes in If-Match. */
  current: ShareSettings
  patch: SharePatch
}

/** PUT /books/{id}/share — only a person on the web (human_only for AI). */
export function usePutShare(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async ({ current, patch }: ShareWrite) =>
      (await request<ShareSettings>(sharePath(bookId), { method: 'PUT', body: patch, ifMatch: current.version })).data,
    onSuccess: (saved) => qc.setQueryData(keys.share(bookId), saved),
  })
}

/**
 * GET /public/books/{token} — no login. The only request the public page
 * makes: a GET, so the client never asks /me for a CSRF token here.
 */
export function usePublicBook(token: string) {
  return useQuery({
    queryKey: keys.publicBook(token),
    queryFn: ({ signal }) => getJson<PublicBook>(`/public/books/${enc(token)}`, { signal }),
    retry: false,
  })
}

/**
 * GET /books/{id}/attachments/{photo_id} for a cover or day picture in the
 * in-app reader (milestone 4 endpoint). A picture is decoration: when it
 * cannot be loaded the reader simply shows none.
 */
export function useReaderPhoto(bookId: string, photoId: string | null) {
  return useQuery({
    queryKey: keys.readerPhoto(bookId, photoId ?? ''),
    queryFn: ({ signal }) => getJson<Attachment>(`/books/${enc(bookId)}/attachments/${enc(photoId ?? '')}`, { signal }),
    enabled: Boolean(photoId),
    retry: false,
  })
}

const FILENAME_STAR = /filename\*=UTF-8''([^;]+)/i
const FILENAME = /filename="?([^";]+)"?/i

function filenameOf(disposition: string | null, fallback: string): string {
  if (disposition) {
    const star = FILENAME_STAR.exec(disposition)?.[1]
    if (star) {
      try {
        return decodeURIComponent(star)
      } catch {
        // fall through to the plain name
      }
    }
    const plain = FILENAME.exec(disposition)?.[1]
    if (plain) return plain
  }
  return fallback
}

export interface ExportFile {
  blob: Blob
  filename: string
}

/**
 * GET /books/{id}/export?format=… as a file. Fetched (not a plain link) so a
 * failure becomes an ApiError the page can word, instead of a broken download.
 */
export async function fetchExport(bookId: string, format: ExportFormat): Promise<ExportFile> {
  const url = new URL(`${API_BASE}/books/${enc(bookId)}/export`, globalThis.location?.origin ?? 'http://localhost')
  url.searchParams.set('format', format)
  let res: Response
  try {
    res = await fetch(url.toString(), { credentials: 'same-origin' })
  } catch {
    throw new ApiError(0, 'network', 'network error')
  }
  if (!res.ok) {
    let body: unknown = null
    try {
      body = (await res.json()) as unknown
    } catch {
      body = null
    }
    throw parseErrorEnvelope(res.status, body)
  }
  const fallback = format === 'markdown' ? 'travelpaper.md' : 'travelpaper.zip'
  return { blob: await res.blob(), filename: filenameOf(res.headers.get('Content-Disposition'), fallback) }
}

export function useExport(bookId: string) {
  return useMutation({ mutationFn: (format: ExportFormat) => fetchExport(bookId, format) })
}
