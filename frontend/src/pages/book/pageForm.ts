import { z } from 'zod'
import { MARKDOWN_MAX, type NewPageInput, type PagePatch } from '@/api/book.types'
import type { Page } from '@/api/types'
import { copy } from '@/copy'

const e = copy.book.pages.editor
const chars = (s: string) => [...s].length

export const pageSchema = z.object({
  title: z
    .string()
    .trim()
    .min(1, e.titleRequired)
    .refine((s) => chars(s) <= 80, e.titleTooLong),
  body_md: z.string().refine((s) => chars(s) <= MARKDOWN_MAX, e.bodyTooLong),
  /** '' = not pinned to a day */
  pinned_date: z.string(),
})

export type PageValues = z.infer<typeof pageSchema>

export function pageDefaults(page: Page | null): PageValues {
  return { title: page?.title ?? '', body_md: page?.body_md ?? '', pinned_date: page?.pinned_date ?? '' }
}

export function newPageInput(v: PageValues): NewPageInput {
  return { title: v.title.trim(), body_md: v.body_md, pinned_date: v.pinned_date || null }
}

/** Only what changed (JSON Merge Patch), so a retry after a conflict keeps the other person's other edits. */
export function pagePatch(page: Page, v: PageValues): PagePatch {
  const next = newPageInput(v)
  const patch: PagePatch = {}
  if (next.title !== page.title) patch.title = next.title
  if (next.body_md !== page.body_md) patch.body_md = next.body_md
  if (next.pinned_date !== page.pinned_date) patch.pinned_date = next.pinned_date
  return patch
}

/** Where a page goes when it moves one step: the id it should follow (null = first), or undefined if it cannot move. */
export function moveTarget(pages: Page[], id: string, dir: 'up' | 'down'): string | null | undefined {
  const i = pages.findIndex((p) => p.id === id)
  if (i < 0) return undefined
  if (dir === 'up') {
    if (i === 0) return undefined
    return pages[i - 2]?.id ?? null
  }
  const next = pages[i + 1]
  return next ? next.id : undefined
}
