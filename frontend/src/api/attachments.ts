import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { apiUrl, getJson, request } from './client'
import { ApiError, parseErrorEnvelope } from './errors'
import { keys } from './keys'
import type { AttachmentTarget, FilingTargetType, InboxList } from './attachments.types'
import type { Attachment, ListResponse } from './types'
import { upload } from './upload'

const enc = encodeURIComponent

const base = (bookId: string) => `/books/${enc(bookId)}/attachments`
const one = (bookId: string, id: string) => `${base(bookId)}/${enc(id)}`

/** GET /books/{id}/inbox: my unfiled attachments, newest first. Nobody else sees them. */
export function useInbox(bookId: string) {
  return useQuery({
    queryKey: keys.inbox(bookId),
    queryFn: ({ signal }) => getJson<InboxList>(`/books/${enc(bookId)}/inbox`, { signal }),
  })
}

/** GET /books/{id}/attachments?target_type=&target_id= — what hangs on one expense, booking or item. */
export function useAttachmentsOn(bookId: string, target: AttachmentTarget, enabled = true) {
  return useQuery({
    queryKey: keys.attachmentsOn(bookId, target.type, target.id),
    queryFn: ({ signal }) =>
      getJson<ListResponse<Attachment>>(base(bookId), {
        signal,
        query: { target_type: target.type, target_id: target.id },
      }),
    enabled,
  })
}

/** GET /books/{id}/attachments/{attachment_id}, e.g. a day's 配图 by `photo_id`. */
/** One attachment by id, as a query any page can use (also with `useQueries`). */
export const attachmentQuery = (bookId: string, id: string) => ({
  queryKey: keys.attachment(bookId, id),
  queryFn: ({ signal }: { signal: AbortSignal }) => getJson<Attachment>(one(bookId, id), { signal }),
})

export function useAttachment(bookId: string, id: string | null) {
  return useQuery({
    queryKey: keys.attachment(bookId, id ?? ''),
    queryFn: ({ signal }) => getJson<Attachment>(one(bookId, id ?? ''), { signal }),
    enabled: Boolean(id),
  })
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
    queryFn: ({ signal }) => fetchAttachmentFile(url ?? '', signal),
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
    const blob = await fetchAttachmentFile(att.urls.content)
    const href = URL.createObjectURL(blob)
    if (tab) tab.location.href = href
    else window.location.assign(href)
  } catch (err) {
    tab?.close()
    throw err
  }
}

export interface UploadOptions {
  target?: { type: FilingTargetType; id: string }
  /** Join an existing change set (`X-Change-Set`), e.g. a batch of photos taken together. */
  changeSet?: string
  onProgress?: (loaded: number, total: number) => void
  signal?: AbortSignal
}

export interface AttachmentWriteResult {
  attachment: Attachment
  changeSetId: string | null
}

/** POST /books/{id}/attachments (multipart). No target = it goes into my 待整理. */
export async function uploadAttachment(bookId: string, file: File, opts: UploadOptions = {}) {
  const res = await upload<Attachment>({
    url: apiUrl(base(bookId)),
    fields: {
      target_type: opts.target?.type,
      target_id: opts.target?.id,
      taken_at: Number.isFinite(file.lastModified) ? new Date(file.lastModified).toISOString() : undefined,
    },
    file,
    changeSet: opts.changeSet,
    onProgress: opts.onProgress,
    signal: opts.signal,
  })
  return { attachment: res.data, changeSetId: res.changeSetId }
}

/** POST …/attachments/{id}/file with If-Match: file it onto an expense, a booking or an item. */
export async function fileAttachment(
  bookId: string,
  att: Attachment,
  target: { type: FilingTargetType; id: string },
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
  | { kind: 'file'; attachment: Attachment; target: { type: FilingTargetType; id: string }; changeSet?: string }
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
