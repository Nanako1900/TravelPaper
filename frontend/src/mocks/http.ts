import { delay, HttpResponse } from 'msw'
import type { ServerErrorCode } from '@/api/errors'
import type { components } from '@/api/schema.gen'
import { db, findBook } from './db'
import { SAMPLE } from './fixtures/sampleTrip'
import { scenario } from './scenario'

/** Every mocked path goes through these so handlers read like the contract. */
export const api = (path: string) => `*/api/v1${path}`
export const auth = (path: string) => `*/auth${path}`

const STATUS: Record<ServerErrorCode, number> = {
  invalid_request: 400,
  unauthenticated: 401,
  forbidden: 403,
  human_only: 403,
  not_found: 404,
  version_conflict: 409,
  needs_second_approval: 409,
  book_archived: 409,
  method_not_allowed: 405,
  rule_violation: 422,
  transfer_already_sent: 422,
  rate_limited: 429,
  payload_too_large: 413,
  internal: 500,
  unavailable: 503,
  album_full: 409,
  upload_reservation_limit: 409,
  checksum_mismatch: 422,
  video_not_supported: 422,
  unsupported_album_file: 422,
  preview_not_ready: 409,
  download_in_progress: 409,
  upload_in_progress: 429,
  album_busy: 429,
  download_limit: 429,
}

/** openapi's closed set of 422 `rule_violation` rule names. */
export type RuleName = components['schemas']['RuleName']

/**
 * The error envelope from api.md "错误". A `rule_violation` must name a rule
 * from openapi's closed set, as the backend does.
 */
export function apiError(code: 'rule_violation', details: { rule: RuleName }): Response
export function apiError(code: Exclude<ServerErrorCode, 'rule_violation'>, details?: Record<string, unknown>): Response
export function apiError(code: ServerErrorCode, details: Record<string, unknown> = {}): Response {
  return HttpResponse.json({ error: { code, message: code.replace(/_/g, ' '), details } }, { status: STATUS[code] })
}

export async function latency(): Promise<void> {
  if (scenario() === 'slow') await delay(1500)
}

/** Returns an error response when the request may not proceed, else null. */
export function guardSession(): Response | null {
  if (scenario() === 'logged-out' || !db.loggedIn) return apiError('unauthenticated')
  return null
}

export function guardWrite(request: Request): Response | null {
  const session = guardSession()
  if (session) return session
  if (request.headers.get('X-TP-CSRF') !== SAMPLE.csrfToken) return apiError('forbidden')
  return null
}

/** `If-Match: "3"` → 3; missing or malformed → null. */
export function ifMatch(request: Request): number | null {
  const raw = request.headers.get('If-Match')
  const m = raw ? /^"?(\d+)"?$/.exec(raw.trim()) : null
  return m ? Number(m[1]) : null
}

/** Version check for PATCH/DELETE (and the booking action POSTs). */
export function guardVersion(request: Request, current: { version: number }, required: boolean): Response | null {
  const v = ifMatch(request)
  if (v === null) return required ? apiError('invalid_request', { fields: ['If-Match'] }) : null
  if (v !== current.version) return apiError('version_conflict', { current })
  return null
}

/** The book, or a 404 / archived response. Non-members get 404 too (api.md not_found). */
export function guardBook(
  bookId: string,
  forWrite = false,
): { book: NonNullable<ReturnType<typeof findBook>> } | { error: Response } {
  if (scenario() === 'error') return { error: apiError('internal') }
  const book = findBook(String(bookId))
  // A deleted book (restorable from 我的旅书 only) and a book I left or was removed from are not there for me.
  const mine = book && db.members.find((m) => m.id === book.me)
  if (!book || book.deleted_at || (mine && mine.status !== 'active')) return { error: apiError('not_found') }
  if (forWrite && book.archived) return { error: apiError('book_archived') }
  return { book }
}

export function written<T>(body: T, changeSetId: string, status = 200) {
  return HttpResponse.json(body as never, { status, headers: { 'X-Change-Set': changeSetId } })
}

export async function readBody(request: Request): Promise<Record<string, unknown>> {
  try {
    const body = (await request.json()) as unknown
    return body && typeof body === 'object' ? (body as Record<string, unknown>) : {}
  } catch {
    return {}
  }
}

/** openapi `Limit`: 20 when absent, 1–100 otherwise. */
export const LIST_DEFAULT = 20
export const LIST_MAX = 100

/**
 * One page of a cursor list, as the backend serves it: `limit` defaults to
 * 20 and must be 1–100; the cursor is the last id of the previous page. A
 * bad `limit` is a 400; a cursor not in the list is a 400 too, except where
 * openapi says 404 (trash, changes).
 */
export function paginate<T>(
  request: Request,
  all: T[],
  idOf: (x: T) => string,
  badCursor: 'invalid_request' | 'not_found' = 'invalid_request',
): Response {
  const q = new URL(request.url).searchParams
  const rawLimit = q.get('limit')
  const limit = rawLimit === null ? LIST_DEFAULT : Number(rawLimit)
  if (!Number.isInteger(limit) || limit < 1 || limit > LIST_MAX || (rawLimit !== null && !/^\d+$/.test(rawLimit)))
    return apiError('invalid_request', { fields: ['limit'] })
  const cursor = q.get('cursor')
  const start = cursor ? all.findIndex((x) => idOf(x) === cursor) + 1 : 0
  if (cursor && start === 0)
    return badCursor === 'not_found' ? apiError('not_found') : apiError('invalid_request', { fields: ['cursor'] })
  const page = all.slice(start, start + limit)
  const more = start + limit < all.length
  const last = page.at(-1)
  return HttpResponse.json({ items: page, next_cursor: more && last ? idOf(last) : null })
}
