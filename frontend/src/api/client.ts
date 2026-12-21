import { noteNetwork } from '@/lib/network'
import { ApiError, parseErrorEnvelope } from './errors'
import type { Me } from './types'

/** docs/contract/api.md "基础路径". */
export const API_BASE = '/api/v1'

type Method = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'

export interface RequestOptions {
  method?: Method
  /** JSON body. Sent as `application/json`. */
  body?: unknown
  /** Entity version for `If-Match`. Required for PATCH and DELETE (api.md "并发"). */
  ifMatch?: number
  /**
   * The one DELETE the contract sends without `If-Match`: restoring a deleted
   * book within 7 days (DELETE /books/{id}/deletion, api.md). Say so explicitly.
   */
  withoutIfMatch?: true
  /** Group this write into an existing change set (`X-Change-Set`). */
  changeSet?: string
  idempotencyKey?: string
  signal?: AbortSignal
  /** Query string parameters; `undefined` values are dropped. */
  query?: Record<string, string | number | boolean | undefined>
}

export interface ApiResponse<T> {
  data: T
  status: number
  /** `X-Change-Set` from a write response; null on reads. */
  changeSetId: string | null
}

// --- CSRF -------------------------------------------------------------------
// The token comes from GET /me. It is kept in memory only.

let csrfToken: string | null = null
let csrfLoading: Promise<string | null> | null = null

export function setCsrfToken(token: string | null): void {
  csrfToken = token
}

async function ensureCsrfToken(): Promise<string | null> {
  if (csrfToken) return csrfToken
  csrfLoading ??= request<Me>('/me')
    .then((r) => {
      csrfToken = r.data.csrf_token
      return csrfToken
    })
    .catch(() => null)
    .finally(() => {
      csrfLoading = null
    })
  return csrfLoading
}

// --- Core -------------------------------------------------------------------

function buildUrl(path: string, query: RequestOptions['query'], base: string): string {
  // Absolute so it also works under jsdom/Node, where fetch rejects relative URLs.
  const url = new URL(`${base}${path}`, globalThis.location?.origin ?? 'http://localhost').toString()
  if (!query) return url
  const params = new URLSearchParams()
  for (const [k, v] of Object.entries(query)) {
    if (v !== undefined) params.set(k, String(v))
  }
  const qs = params.toString()
  return qs ? `${url}?${qs}` : url
}

async function buildHeaders(method: Method, opts: RequestOptions): Promise<Headers> {
  if ((method === 'PATCH' || method === 'DELETE') && opts.ifMatch === undefined && !opts.withoutIfMatch) {
    throw new Error(`${method} requires ifMatch (api.md concurrency rule)`)
  }
  const headers = new Headers({ Accept: 'application/json' })
  if (opts.body !== undefined) headers.set('Content-Type', 'application/json')
  if (method !== 'GET') {
    const token = await ensureCsrfToken()
    if (token) headers.set('X-TP-CSRF', token)
  }
  if (opts.ifMatch !== undefined) headers.set('If-Match', `"${opts.ifMatch}"`)
  if (opts.changeSet) headers.set('X-Change-Set', opts.changeSet)
  if (opts.idempotencyKey) headers.set('Idempotency-Key', opts.idempotencyKey)
  return headers
}

async function readJson(res: Response): Promise<unknown> {
  if (res.status === 204) return null
  const text = await res.text()
  if (!text) return null
  try {
    return JSON.parse(text) as unknown
  } catch {
    return undefined
  }
}

async function send<T>(path: string, opts: RequestOptions, base: string): Promise<ApiResponse<T>> {
  const method = opts.method ?? 'GET'
  const headers = await buildHeaders(method, opts)
  let res: Response
  try {
    res = await fetch(buildUrl(path, opts.query, base), {
      method,
      headers,
      body: opts.body === undefined ? undefined : JSON.stringify(opts.body),
      credentials: 'same-origin',
      signal: opts.signal,
    })
  } catch (err) {
    if (err instanceof DOMException && err.name === 'AbortError') throw err
    noteNetwork(true)
    throw new ApiError(0, 'network', 'network error')
  }
  noteNetwork(false)

  const body = await readJson(res)
  if (!res.ok) {
    const error = parseErrorEnvelope(res.status, body)
    const retryAfter = Number(res.headers.get('Retry-After'))
    if (retryAfter > 0) error.details.retry_after = retryAfter
    if (error.code === 'unauthenticated') setCsrfToken(null)
    throw error
  }
  if (body === undefined) throw new ApiError(res.status, 'unknown', 'invalid json')
  return { data: body as T, status: res.status, changeSetId: res.headers.get('X-Change-Set') }
}

/** Call `/api/v1{path}`. Throws `ApiError` for every non-2xx answer. */
export function request<T>(path: string, opts: RequestOptions = {}): Promise<ApiResponse<T>> {
  return send<T>(path, opts, API_BASE)
}

/** Call `/auth{path}` — login lives at the root, outside `/api/v1` (api.md 登录与我). */
export function authRequest<T>(path: string, opts: RequestOptions = {}): Promise<ApiResponse<T>> {
  return send<T>(path, opts, '/auth')
}

/** Shorthand for reads where only the body matters. */
export async function getJson<T>(path: string, opts: Omit<RequestOptions, 'method' | 'body'> = {}): Promise<T> {
  return (await request<T>(path, opts)).data
}

// --- For transports that cannot use `request` --------------------------------
// Milestone 4: multipart uploads (with progress) and file bytes.

/** The session's CSRF token for a non-GET request made outside `request`. */
export function sessionCsrfToken(): Promise<string | null> {
  return ensureCsrfToken()
}

/** Absolute URL of `/api/v1{path}`. */
export function apiUrl(path: string, query?: RequestOptions['query']): string {
  return buildUrl(path, query, API_BASE)
}

// --- Lists ------------------------------------------------------------------

/** The largest page the API serves (openapi `Limit`); the default is 20. */
export const PAGE_LIMIT = 100

/**
 * Every page of a cursor list (`{ items, next_cursor }`), `limit=100` at a
 * time, merged into one list. Stops after `maxPages` so a runaway cursor
 * cannot loop forever; `next_cursor` is then the one to continue from.
 */
export async function getAllPages<T>(
  path: string,
  opts: Omit<RequestOptions, 'method' | 'body'> = {},
  maxPages = 50,
): Promise<{ items: T[]; next_cursor: string | null }> {
  const items: T[] = []
  let cursor: string | null = null
  for (let page = 0; page < maxPages; page++) {
    const query: RequestOptions['query'] = { ...opts.query, limit: PAGE_LIMIT, cursor: cursor ?? undefined }
    const data: { items: T[]; next_cursor: string | null } = await getJson(path, { ...opts, query })
    items.push(...data.items)
    cursor = data.next_cursor
    if (!cursor) break
  }
  return { items, next_cursor: cursor }
}
