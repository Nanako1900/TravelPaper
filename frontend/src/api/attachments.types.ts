/**
 * Milestone 4 shapes (data-model.md 附件 and 组合结构, api.md 附件、待整理、配图).
 * Kept next to the API module so the shared types.ts only grows by the
 * `Attachment.photo` credit fields.
 */
import type { Attachment, AttachmentTargetType, Id, ListResponse } from './types'

/** Where an attachment hangs. For `day` the id is the date; for `book` the book id. */
export interface AttachmentTarget {
  type: AttachmentTargetType
  id: Id
}

/** What an inbox item can be filed onto (POST …/attachments/{id}/file). */
export type FilingTargetType = 'expense' | 'booking' | 'item'

/** What can carry a 配图 (POST …/photos). */
export type PhotoTargetType = 'item' | 'day' | 'book'

export type PhotoOrigin = NonNullable<Attachment['photo']>['origin']

/** GET /books/{id}/inbox — my own unfiled attachments, newest first. */
export type InboxList = ListResponse<Attachment>

/** Multipart fields of POST /books/{id}/attachments, besides `file`. No target = the inbox. */
export interface AttachmentUploadFields {
  target_type?: FilingTargetType
  target_id?: Id
  /** When it was taken, if the client knows; the server prefers the picture's own record. */
  taken_at?: string
}

/** Body of POST /books/{id}/attachments/{attachment_id}/file. */
export interface FileAttachmentBody {
  target: { type: FilingTargetType; id: Id }
}

/** Multipart fields of POST /books/{id}/photos, besides `file` (an image). */
export interface PhotoUploadFields {
  target_type: PhotoTargetType
  target_id: Id
  origin: PhotoOrigin
  source_name: string
  /** Required when `origin` is `external`. */
  source_url?: string
  author?: string
  license?: string
}
