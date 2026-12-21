import type { DehydratedState, Query, QueryKey } from '@tanstack/react-query'

/**
 * Which answers are kept on this device between launches (README "Local cache").
 * An allow-list: anything not named here — the public read-only page, every
 * attachment (my 待整理 and its private files, the bytes of pictures), album
 * photos' bytes and my unfinished uploads, invite
 * and share links, AI connections, the trash, comparisons — stays in memory only.
 */
const BOOK_PARTS = new Set(['day', 'bookings', 'members', 'ledger', 'pages', 'journal', 'snapshots'])

export function shouldPersistKey(key: QueryKey): boolean {
  const [head, second, part, sub] = key
  if (head === 'me') return key.length === 1 || (second === 'attention' && key.length === 2)
  if (head === 'books') return key.length === 1
  if (head !== 'book' || typeof second !== 'string') return false
  if (key.length === 2) return true // the overview
  if (part === 'changes') return sub === 'feed' || sub === 'held'
  // 图册: the counts and the list of ready photos (names, days, sizes; no place data, no file
  // addresses), so the album and its entries open offline. Never my unfinished or deleted ones.
  if (part === 'album') return sub === 'summary' || sub === 'photos'
  return typeof part === 'string' && BOOK_PARTS.has(part)
}

/** Only answers that arrived in full; never a failure or a half-loaded list. */
export function shouldPersistQuery(query: Query): boolean {
  return query.state.status === 'success' && query.state.data !== undefined && shouldPersistKey(query.queryKey)
}

/** Fields that must never reach storage, whatever query carries them. */
const SECRET_FIELDS = ['csrf_token']

function withoutSecrets(data: unknown): unknown {
  if (!data || typeof data !== 'object' || Array.isArray(data)) return data
  const copy: Record<string, unknown> = { ...(data as Record<string, unknown>) }
  for (const f of SECRET_FIELDS) delete copy[f]
  return copy
}

/** The state as it is written to storage: secrets removed, no mutations. */
export function scrubForStorage(state: DehydratedState): DehydratedState {
  return {
    mutations: [],
    queries: state.queries.map((q) => ({ ...q, state: { ...q.state, data: withoutSecrets(q.state.data) } })),
  }
}

/** The person a stored or live cache belongs to: the `id` of the `['me']` answer (null: nobody). */
export function ownerOf(state: DehydratedState): string | null {
  const me = state.queries.find((q) => q.queryKey.length === 1 && q.queryKey[0] === 'me')
  const data = me?.state.data as { id?: unknown } | null | undefined
  return typeof data?.id === 'string' ? data.id : null
}
