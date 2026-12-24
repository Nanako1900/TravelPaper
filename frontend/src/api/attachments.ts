import {
  useInfiniteQuery,
  useMutation,
  useQueries,
  useQuery,
  useQueryClient,
  type InfiniteData,
  type QueryClient,
} from '@tanstack/react-query'
import { apiUrl, getJson, request } from './client'
import { ApiError, parseErrorEnvelope } from './errors'
import { keys } from './keys'
import type { AttachmentTarget, InboxList } from './attachments.types'
import type { Attachment } from './types'
import { upload, type UploadPart as Part } from './upload'

const enc = encodeURIComponent

const base = (bookId: string) => `/books/${enc(bookId)}/attachments`
const one = (bookId: string, id: string) => `${base(bookId)}/${enc(id)}`

/**
 * Files and descriptions kept on this phone (features/vouchers: booking
 * vouchers, for the person logged in). Set once the app runs; asked before
 * the network for a file (its bytes never change) and after it for a
 * description (which may), so a voucher opens without a signal.
 */
export interface LocalAttachments {
  file(url: string): Promise<Blob | null>
  meta(bookId: string, id: string): Promise<Attachment | null>
}

let local: LocalAttachments | null = null

export function setLocalAttachments(next: LocalAttachments | null): void {
  local = next
}

const localFile = (url: string) => (local ? local.file(url).catch(() => null) : Promise.resolve(null))

/** The network first; without an answer, the copy kept on this phone if there is one. */
async function readAttachment(bookId: string, id: string, signal?: AbortSignal): Promise<Attachment> {
  try {
    return await getJson<Attachment>(one(bookId, id), { signal })
  } catch (err) {
    const kept =
      err instanceof ApiError && err.code === 'network' ? await local?.meta(bookId, id).catch(() => null) : null
    if (kept) return kept
    throw err
  }
}

/** openapi Limit: 20 by default, 100 at most. Lists ask for the most and page on. */
export const PAGE_LIMIT = 100

/**
 * GET /books/{id}/inbox: my unfiled attachments, newest first. Nobody else
 * sees them. Paged (`limit`, `cursor`); `fetchNextPage` reads the next 100.
 */
export function useInbox(bookId: string) {
  return useInfiniteQuery({
    queryKey: keys.inbox(bookId),
    initialPageParam: null as string | null,
    queryFn: ({ signal, pageParam }) =>
      getJson<InboxList>(`/books/${enc(bookId)}/inbox`, {
        signal,
        query: { limit: PAGE_LIMIT, cursor: pageParam ?? undefined },
      }),
    getNextPageParam: (last) => last.next_cursor,
    select: (data) => ({ items: data.pages.flatMap((p) => p.items), hasMore: data.pages.at(-1)?.next_cursor != null }),
  })
}

/** Take a filed picture out of the kept 待整理 list at once, so it is not offered until the list is read again. */
export function dropFromInbox(qc: QueryClient, bookId: string, id: string): void {
  qc.setQueryData<InfiniteData<InboxList>>(
    keys.inbox(bookId),
    (old) => old && { ...old, pages: old.pages.map((p) => ({ ...p, items: p.items.filter((a) => a.id !== id) })) },
  )
}

/** One attachment by id, as a query any page can use (also with `useQueries`). */
export const attachmentQuery = (bookId: string, id: string) => ({
  queryKey: keys.attachment(bookId, id),
  queryFn: ({ signal }: { signal: AbortSignal }) => readAttachment(bookId, id, signal),
  // Tried even when the browser says it is offline: the kept copy answers then.
  networkMode: 'offlineFirst' as const,
})

/**
 * The attachments behind an entity's `attachment_ids` (or `photo_ids`): there
 * is no list endpoint, so each is read with GET …/attachments/{id}, in
 * parallel and cached per id. Order follows `ids`.
 */
export function useAttachmentsById(bookId: string, ids: readonly string[]) {
  return useQueries({
    queries: ids.map((id) => attachmentQuery(bookId, id)),
    combine: (results) => ({
      entries: results.map((r, i) => ({ id: ids[i] ?? '', query: r })),
      isPending: results.some((r) => r.isPending),
    }),
  })
}

export function useAttachment(bookId: string, id: string | null) {
  return useQuery({ ...attachmentQuery(bookId, id ?? ''), enabled: Boolean(id) })
}

/**
 * The bytes behind `urls.content` / `urls.thumb`. Read with the session like
 * any other API call (architecture.md §7: no guessable public address), so
 * pictures are shown from a blob and not from a plain `<img src>`.
 */
export async function fetchAttachmentFile(url: string, signal?: AbortSignal): Promise<Blob> {
  let res: Response
  try {
    res = await fetch(new URL(url, globalThis.location?.origin ?? 'http://localhost').toString(), {
      credentials: 'same-origin',
      signal,
    })
  } catch (err) {
    if (err instanceof DOMException && err.name === 'AbortError') throw err
    throw new ApiError(0, 'network', 'network error')
  }
  if (!res.ok) {
    const text = await res.text()
    let body: unknown = null
    try {
      body = text ? (JSON.parse(text) as unknown) : null
    } catch {
      body = null
    }
    throw parseErrorEnvelope(res.status, body)
  }
  return res.blob()
}

export function useAttachmentFile(bookId: string, url: string | null) {
  return useQuery({
    queryKey: keys.attachmentFile(bookId, url ?? ''),
    queryFn: async ({ signal }) => (await localFile(url ?? '')) ?? fetchAttachmentFile(url ?? '', signal),
    networkMode: 'offlineFirst',
    enabled: Boolean(url),
    staleTime: Infinity,
    gcTime: 5 * 60_000,
  })
}

/**
 * Open a PDF (or any file) in a new tab. The tab is opened first, inside the
 * click, so popup blockers let it through; it is pointed at the bytes once they arrive.
 */
export async function openAttachmentInNewTab(att: Attachment): Promise<void> {
  const tab = window.open('', '_blank')
  try {
    const blob = (await localFile(att.urls.content)) ?? (await fetchAttachmentFile(att.urls.content))
    const href = URL.createObjectURL(blob)
    if (tab) tab.location.href = href
    else window.location.assign(href)
  } catch (err) {
    tab?.close()
    throw err
  }
}

export interface UploadOptions {
  target?: AttachmentTarget
  /** Join an existing change set (`X-Change-Set`), e.g. a batch of photos taken together. */
  changeSet?: string
  idempotencyKey?: string
  onProgress?: (loaded: number, total: number) => void
  signal?: AbortSignal
}

export interface AttachmentWriteResult {
  attachment: Attachment
  changeSetId: string | null
}

/** When the file was made, if the device says: the server prefers the picture's own record. */
export function takenAtOf(file: File): string | undefined {
  return Number.isFinite(file.lastModified) && file.lastModified > 0
    ? new Date(file.lastModified).toISOString()
    : undefined
}

/**
 * POST /books/{id}/attachments (multipart): `file`, `target` as one
 * `application/json` part, `taken_at` as text. No target = my 待整理.
 */
export async function uploadAttachment(bookId: string, file: File, opts: UploadOptions = {}) {
  const parts: Part[] = []
  if (opts.target) parts.push({ name: 'target', json: { type: opts.target.type, id: opts.target.id } })
  const takenAt = takenAtOf(file)
  if (takenAt) parts.push({ name: 'taken_at', text: takenAt })
  const res = await upload<Attachment>({
    url: apiUrl(base(bookId)),
    parts,
    file,
    changeSet: opts.changeSet,
    idempotencyKey: opts.idempotencyKey,
    onProgress: opts.onProgress,
    signal: opts.signal,
  })
  return { attachment: res.data, changeSetId: res.changeSetId }
}

/** POST …/attachments/{id}/file with If-Match: file it onto an expense, a booking or an item. */
export async function fileAttachment(
  bookId: string,
  att: Attachment,
  target: AttachmentTarget,
  changeSet?: string,
): Promise<AttachmentWriteResult> {
  const res = await request<Attachment>(`${one(bookId, att.id)}/file`, {
    method: 'POST',
    body: { target },
    ifMatch: att.version,
    changeSet,
  })
  return { attachment: res.data, changeSetId: res.changeSetId }
}

/** DELETE …/attachments/{id} with If-Match. It goes to the trash and can be undone. */
export async function deleteAttachment(bookId: string, att: Attachment): Promise<{ changeSetId: string | null }> {
  const res = await request<null>(one(bookId, att.id), { method: 'DELETE', ifMatch: att.version })
  return { changeSetId: res.changeSetId }
}

/**
 * After any attachment write: the attachment lists and the overview's inbox
 * count; `wide` also refreshes everything else in the book (a filed or removed
 * attachment changes its target's `attachment_ids`, a photo its target).
 */
export function refreshAttachments(qc: QueryClient, bookId: string, wide: boolean): void {
  if (wide) {
    void qc.invalidateQueries({ queryKey: keys.book(bookId) })
    return
  }
  void qc.invalidateQueries({ queryKey: keys.attachments(bookId) })
  void qc.invalidateQueries({ queryKey: keys.book(bookId), exact: true })
}

export type AttachmentWrite =
  | { kind: 'file'; attachment: Attachment; target: AttachmentTarget; changeSet?: string }
  | { kind: 'delete'; attachment: Attachment }

export function useAttachmentWrite(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (w: AttachmentWrite): Promise<{ changeSetId: string | null }> =>
      w.kind === 'file'
        ? fileAttachment(bookId, w.attachment, w.target, w.changeSet)
        : deleteAttachment(bookId, w.attachment),
    onSuccess: (_res, w) => refreshAttachments(qc, bookId, w.kind === 'file' || w.attachment.target !== null),
  })
}
