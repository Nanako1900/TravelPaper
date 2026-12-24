import type { AiConnection, AiConnectionPatch } from '@/api/ai.types'
import { sameValue } from '@/lib/equal'

/** 改范围 while it is open: the form, and what it is measured against. */
export interface ScopeForm {
  /** Sorted, so ticking a book off and on is no change. */
  bookIds: string[]
  access: AiConnection['access']
  /** As ticked; it only counts together with 可以改 (`mayCreate`). */
  canCreate: boolean
  /** The connection I started from. Its version is the one I saw; fields I did not touch follow a conflict. */
  base: AiConnection
  /** What is stored now, while I have to choose between it and mine. */
  theirs: AiConnection | null
}

const fields = (c: AiConnection) => ({
  bookIds: [...c.book_ids].sort(),
  access: c.access,
  canCreate: c.can_create_books,
})

export const openForm = (conn: AiConnection): ScopeForm => ({ ...fields(conn), base: conn, theirs: null })

export const toggleBook = (f: ScopeForm, id: string): ScopeForm => ({
  ...f,
  bookIds: f.bookIds.includes(id) ? f.bookIds.filter((b) => b !== id) : [...f.bookIds, id].sort(),
})

/** Opening a book is a write: read-only with "能替我开新书" is never saved. */
export const mayCreate = (f: ScopeForm) => f.access === 'write' && f.canCreate

/**
 * Someone saved first. What I did not touch takes their value, so the form shows what 还是用我的 will save.
 * Mine is what differs from where I started, or from what an earlier conflict showed me.
 */
export function withConflict(f: ScopeForm, theirs: AiConnection): ScopeForm {
  const [now, base, last] = [fields(theirs), fields(f.base), fields(f.theirs ?? f.base)]
  const mine = (k: keyof typeof now) => !sameValue(f[k], base[k]) || !sameValue(f[k], last[k])
  return {
    bookIds: mine('bookIds') ? f.bookIds : now.bookIds,
    access: mine('access') ? f.access : now.access,
    canCreate: mine('canCreate') ? f.canCreate : now.canCreate,
    base: {
      ...f.base,
      book_ids: mine('bookIds') ? f.base.book_ids : theirs.book_ids,
      access: mine('access') ? f.base.access : theirs.access,
      can_create_books: mine('canCreate') ? f.base.can_create_books : theirs.can_create_books,
    },
    theirs,
  }
}

/** Only where the form differs from what is stored, as far as I know: the rest is left out and keeps its value. */
export function toPatch(f: ScopeForm): AiConnectionPatch {
  const on = f.theirs ?? f.base
  const patch: AiConnectionPatch = {}
  if (!sameValue(f.bookIds, fields(on).bookIds)) patch.book_ids = f.bookIds
  if (f.access !== on.access) patch.access = f.access
  if (mayCreate(f) !== on.can_create_books) patch.can_create_books = mayCreate(f)
  return patch
}

/** It only takes access back: the same books, and nothing opened. Safe without having seen the list of books. */
export const onlyTakesBack = (p: AiConnectionPatch) =>
  !p.book_ids && p.access !== 'write' && p.can_create_books !== true

/** I only ticked 能替我开新书, and they made it read-only: 可以改 is for me to choose, never implied. */
export const needsWrite = (f: ScopeForm) =>
  f.theirs !== null && f.base.access === 'read' && !mayCreate(f) && f.canCreate
