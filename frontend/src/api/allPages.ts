import { getJson } from './client'
import type { ListResponse } from './types'

/** The server's largest page (openapi Limit: 1–100, default 20). */
export const MAX_PAGE_SIZE = 100
/** Stop following cursors after this many pages, so a broken cursor cannot loop forever. */
const MAX_PAGES = 50

/** Every page of a cursor list, `limit=100` each, items in server order. */
export async function allPages<T>(
  path: string,
  signal: AbortSignal,
  query: Record<string, string | number | boolean | undefined> = {},
): Promise<ListResponse<T>> {
  const items: T[] = []
  let cursor: string | undefined
  for (let page = 0; page < MAX_PAGES; page++) {
    const res = await getJson<ListResponse<T>>(path, { signal, query: { ...query, limit: MAX_PAGE_SIZE, cursor } })
    items.push(...res.items)
    if (!res.next_cursor) return { items, next_cursor: null }
    cursor = res.next_cursor
  }
  return { items, next_cursor: cursor ?? null }
}
