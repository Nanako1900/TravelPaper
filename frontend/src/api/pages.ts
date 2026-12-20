import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { NewPageInput, PageList, PagePatch } from './book.types'
import { getJson, request } from './client'
import { keys } from './keys'
import type { Page } from './types'

const enc = encodeURIComponent
const pagesPath = (bookId: string) => `/books/${enc(bookId)}/pages`
const pagePath = (bookId: string, pageId: string) => `${pagesPath(bookId)}/${enc(pageId)}`

/** GET /books/{id}/pages — every free page, in `sort` order. */
export function pagesQuery(bookId: string) {
  return {
    queryKey: keys.pages(bookId),
    queryFn: ({ signal }: { signal?: AbortSignal }) => getJson<PageList>(pagesPath(bookId), { signal }),
  }
}

export function usePages(bookId: string) {
  return useQuery(pagesQuery(bookId))
}

export interface PageWriteResult {
  page: Page | null
  changeSetId: string | null
}

/**
 * A page write. `move` puts the page right after `afterPageId` (null = first),
 * the same way items move (api.md 里程碑 5).
 */
export type PageWrite =
  | { kind: 'create'; input: NewPageInput }
  | { kind: 'edit'; page: Page; patch: PagePatch }
  | { kind: 'move'; page: Page; afterPageId: string | null }
  | { kind: 'delete'; page: Page }

async function writePage(bookId: string, w: PageWrite): Promise<PageWriteResult> {
  switch (w.kind) {
    case 'create': {
      const res = await request<Page>(pagesPath(bookId), { method: 'POST', body: w.input })
      return { page: res.data, changeSetId: res.changeSetId }
    }
    case 'edit': {
      const res = await request<Page>(pagePath(bookId, w.page.id), {
        method: 'PATCH',
        body: w.patch,
        ifMatch: w.page.version,
      })
      return { page: res.data, changeSetId: res.changeSetId }
    }
    case 'move': {
      const res = await request<Page>(`${pagePath(bookId, w.page.id)}/move`, {
        method: 'POST',
        body: { after_page_id: w.afterPageId },
        ifMatch: w.page.version,
      })
      return { page: res.data, changeSetId: res.changeSetId }
    }
    case 'delete': {
      const res = await request<null>(pagePath(bookId, w.page.id), { method: 'DELETE', ifMatch: w.page.version })
      return { page: null, changeSetId: res.changeSetId }
    }
  }
}

export function usePageWrite(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (w: PageWrite) => writePage(bookId, w),
    onSettled: () => qc.invalidateQueries({ queryKey: keys.pages(bookId) }),
  })
}
