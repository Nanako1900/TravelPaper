import { HttpResponse, http } from 'msw'
import type { Book, Page } from '@/api/types'
import { bumped, commit, db, moveToTrash } from '../db'
import { api, apiError, guardBook, guardSession, guardVersion, guardWrite, latency, readBody, written } from '../http'
import { newId } from '../ids'
import { sortBetween } from './itinerary'

/** openapi Page: title 1–80, body up to 65536 characters of Markdown (the web form keeps 20000). */
export const PAGE_LIMITS = { title: 80, body: 65536 }
const DATE = /^\d{4}-\d{2}-\d{2}$/

export function pagesOf(bookId: string): Page[] {
  return db.pages.filter((p) => p.book_id === bookId).sort((a, b) => a.sort.localeCompare(b.sort))
}

const findPage = (bookId: string, id: unknown) => db.pages.find((p) => p.id === id && p.book_id === bookId)

type Fields = Partial<Pick<Page, 'title' | 'body_md' | 'pinned_date'>>

/** Validated fields from a body, the names of the bad ones, or a rule refusal (date outside the book: 422). */
function readFields(book: Book, body: Record<string, unknown>, creating: boolean): Fields | string[] | Response {
  const out: Fields = {}
  const bad: string[] = []
  if ('title' in body || creating) {
    const t = typeof body.title === 'string' ? body.title.trim() : ''
    if (!t || [...t].length > PAGE_LIMITS.title) bad.push('title')
    else out.title = t
  }
  if ('body_md' in body || creating) {
    const b = body.body_md ?? ''
    if (typeof b !== 'string' || [...b].length > PAGE_LIMITS.body) bad.push('body_md')
    else out.body_md = b
  }
  if ('pinned_date' in body) {
    const d = body.pinned_date
    if (d === null) out.pinned_date = null
    else if (typeof d !== 'string' || !DATE.test(d)) bad.push('pinned_date')
    else if (d < book.start_date || d > book.end_date) return apiError('rule_violation', { rule: 'date_outside_book' })
    else out.pinned_date = d
  }
  return bad.length ? bad : out
}

export const pageHandlers = [
  http.get(api('/books/:bookId/pages'), async ({ params }) => {
    await latency()
    const blocked = guardSession()
    if (blocked) return blocked
    const r = guardBook(String(params.bookId))
    if ('error' in r) return r.error
    return HttpResponse.json({ items: pagesOf(r.book.id), next_cursor: null })
  }),

  http.get(api('/books/:bookId/pages/:pageId'), async ({ params }) => {
    await latency()
    const blocked = guardSession()
    if (blocked) return blocked
    const r = guardBook(String(params.bookId))
    if ('error' in r) return r.error
    const page = findPage(r.book.id, params.pageId)
    return page ? HttpResponse.json(page) : apiError('not_found')
  }),

  http.post(api('/books/:bookId/pages'), async ({ params, request }) => {
    await latency()
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const r = guardBook(String(params.bookId), true)
    if ('error' in r) return r.error
    const fields = readFields(r.book, await readBody(request), true)
    if (fields instanceof Response) return fields
    if (Array.isArray(fields)) return apiError('invalid_request', { fields })
    const now = new Date().toISOString()
    const page: Page = {
      id: newId(),
      book_id: r.book.id,
      version: 1,
      created_at: now,
      updated_at: now,
      updated_by_member_id: r.book.me,
      title: fields.title ?? '',
      body_md: fields.body_md ?? '',
      pinned_date: fields.pinned_date ?? null,
      kind: 'page',
      // New pages go last.
      sort: sortBetween(pagesOf(r.book.id).at(-1)?.sort ?? '', null),
    }
    const cs = commit(r.book.id, [{ collection: 'pages', id: page.id, action: 'create', before: null, after: page }], {
      join: request.headers.get('X-Change-Set'),
    })
    return written(page, cs, 201)
  }),

  http.patch(api('/books/:bookId/pages/:pageId'), async ({ params, request }) => {
    await latency()
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const r = guardBook(String(params.bookId), true)
    if ('error' in r) return r.error
    const page = findPage(r.book.id, params.pageId)
    if (!page) return apiError('not_found')
    const conflict = guardVersion(request, page, true)
    if (conflict) return conflict
    const fields = readFields(r.book, await readBody(request), false)
    if (fields instanceof Response) return fields
    if (Array.isArray(fields)) return apiError('invalid_request', { fields })
    const next = bumped(page, fields, r.book.me)
    const cs = commit(r.book.id, [{ collection: 'pages', id: page.id, action: 'update', before: page, after: next }], {
      join: request.headers.get('X-Change-Set'),
    })
    return written(next, cs)
  }),

  http.post(api('/books/:bookId/pages/:pageId/move'), async ({ params, request }) => {
    await latency()
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const r = guardBook(String(params.bookId), true)
    if ('error' in r) return r.error
    const page = findPage(r.book.id, params.pageId)
    if (!page) return apiError('not_found')
    const conflict = guardVersion(request, page, true)
    if (conflict) return conflict
    const body = await readBody(request)
    const others = pagesOf(r.book.id).filter((p) => p.id !== page.id)
    const afterId = body.after_page_id
    // openapi MovePageInput: after_page_id is required (null = first); a page not in the list (or itself) is 422.
    if (
      !('after_page_id' in body) ||
      (afterId !== null && typeof afterId !== 'string') ||
      Object.keys(body).length !== 1
    )
      return apiError('invalid_request', { fields: ['after_page_id'] })
    const at = afterId === null ? -1 : others.findIndex((p) => p.id === afterId)
    if (afterId !== null && at < 0) return apiError('rule_violation', { rule: 'invalid_move_target' })
    const sort = sortBetween(others[at]?.sort ?? '', others[at + 1]?.sort ?? null)
    const next = bumped(page, { sort }, r.book.me)
    const cs = commit(r.book.id, [{ collection: 'pages', id: page.id, action: 'move', before: page, after: next }], {
      join: request.headers.get('X-Change-Set'),
    })
    return written(next, cs)
  }),

  http.delete(api('/books/:bookId/pages/:pageId'), async ({ params, request }) => {
    await latency()
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const r = guardBook(String(params.bookId), true)
    if ('error' in r) return r.error
    const page = findPage(r.book.id, params.pageId)
    if (!page) return apiError('not_found')
    const conflict = guardVersion(request, page, true)
    if (conflict) return conflict
    moveToTrash('pages', page, r.book.me)
    const cs = commit(r.book.id, [{ collection: 'pages', id: page.id, action: 'delete', before: page, after: null }], {
      join: request.headers.get('X-Change-Set'),
    })
    return new HttpResponse(null, { status: 204, headers: { 'X-Change-Set': cs } })
  }),
]
