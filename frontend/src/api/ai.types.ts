/**
 * Milestone 3: an AI connection as GET /me/ai-connections returns it
 * (data-model.md AI 连接 `AIConnection`, sharpened). Hand-written like types.ts.
 */
import type { AIConnection, Id, Timestamp } from './types'

export interface AiConnection extends AIConnection {
  /** Changed by PATCH; send it as If-Match on PATCH and DELETE. */
  version: number
  /** When it was connected (the consent was given). */
  created_at: Timestamp
}

/** PATCH /me/ai-connections/{id}: any of these. */
export interface AiConnectionPatch {
  book_ids?: Id[]
  access?: AiConnection['access']
  can_create_books?: boolean
  hold_changes?: boolean
}
