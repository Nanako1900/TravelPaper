import { sessionCsrfToken } from './client'
import { ApiError, parseErrorEnvelope } from './errors'

/** One form part besides the file: plain text, or a JSON object sent as an `application/json` part. */
export type UploadPart = { name: string; text: string } | { name: string; json: unknown }

/** One multipart request: the parts in order, the file last. Uploads never send If-Match. */
export interface UploadRequest {
  url: string
  parts: UploadPart[]
  file: File
  changeSet?: string
  /** Sending the same file again with this key returns the first result (api.md 幂等). */
  idempotencyKey?: string
  onProgress?: (loaded: number, total: number) => void
  signal?: AbortSignal
}

export interface UploadResponse {
  status: number
  /** Raw response text. */
  body: string
  changeSetId: string | null
}

export type UploadTransport = (req: UploadRequest, headers: Record<string, string>) => Promise<UploadResponse>

/**
 * openapi `encoding`: `target` and `photo` are `application/json` parts,
 * `taken_at` a plain text part. Each name appears once.
 */
function formOf(req: UploadRequest): FormData {
  const form = new FormData()
  for (const p of req.parts) {
    if ('json' in p) form.append(p.name, new Blob([JSON.stringify(p.json)], { type: 'application/json' }))
    else form.append(p.name, p.text)
  }
  form.append('file', req.file, req.file.name)
  return form
}

/** XMLHttpRequest, because fetch cannot report upload progress. */
const xhrTransport: UploadTransport = (req, headers) =>
  new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('POST', req.url)
    xhr.withCredentials = true
    for (const [k, v] of Object.entries(headers)) xhr.setRequestHeader(k, v)
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) req.onProgress?.(e.loaded, e.total)
    }
    xhr.onload = () =>
      resolve({ status: xhr.status, body: xhr.responseText, changeSetId: xhr.getResponseHeader('X-Change-Set') })
    xhr.onerror = () => reject(new ApiError(0, 'network', 'network error'))
    xhr.onabort = () => reject(new DOMException('aborted', 'AbortError'))
    req.signal?.addEventListener('abort', () => xhr.abort())
    xhr.send(formOf(req))
  })

let transport: UploadTransport = xhrTransport

/**
 * Tests only: jsdom's XMLHttpRequest goes around MSW, so tests swap in a
 * fetch-based transport (features/attachments/testUtils.ts).
 */
export function setUploadTransport(next: UploadTransport | null): void {
  transport = next ?? xhrTransport
}

function parse(text: string): unknown {
  if (!text) return null
  try {
    return JSON.parse(text) as unknown
  } catch {
    return undefined
  }
}

/** POST a multipart form. Throws `ApiError` for every non-2xx answer, like `request`. */
export async function upload<T>(req: UploadRequest): Promise<{ data: T; changeSetId: string | null }> {
  const headers: Record<string, string> = { Accept: 'application/json' }
  const token = await sessionCsrfToken()
  if (token) headers['X-TP-CSRF'] = token
  if (req.changeSet) headers['X-Change-Set'] = req.changeSet
  if (req.idempotencyKey) headers['Idempotency-Key'] = req.idempotencyKey
  const res = await transport(req, headers)
  const body = parse(res.body)
  if (res.status < 200 || res.status >= 300) throw parseErrorEnvelope(res.status, body)
  if (body === undefined) throw new ApiError(res.status, 'unknown', 'invalid json')
  return { data: body as T, changeSetId: res.changeSetId }
}
