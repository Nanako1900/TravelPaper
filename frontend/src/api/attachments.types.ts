/**
 * Milestone 4 shapes, taken from the generated openapi types (schema.gen.ts):
 * 附件、待整理、配图. The `Attachment` entity itself stays in types.ts.
 */
import type { components } from './schema.gen'
import type { Attachment, Id, ListResponse } from './types'

type S = components['schemas']

/** What an inbox item or an upload can hang on (openapi AttachmentTarget). */
export type AttachmentTarget = S['AttachmentTarget']
export type FilingTargetType = AttachmentTarget['type']

/** What can carry a 配图 (openapi PhotoTarget). For `day` the id is the date; for `book` the book id. */
export type PhotoTarget = S['PhotoTarget']
export type PhotoTargetType = PhotoTarget['type']

/** The credit every 配图 carries (openapi PhotoSource). */
export type PhotoSource = S['PhotoSource']
export type PhotoOrigin = PhotoSource['origin']

/**
 * The `photo` JSON part of POST /photos. Same as PhotoSource, except that
 * `source_url` may be left out for a picture I took myself.
 *
 * PM decision (#29 follow-up): a picture of my own needs no original address.
 * The backend (openapi 0.6.0) still requires `source_url` on every origin and
 * answers 400 `photo` until it is relaxed; the mock already follows the decision.
 */
export type PhotoCredit = Omit<PhotoSource, 'source_url'> & { source_url?: string }

/** GET /books/{id}/inbox — my own unfiled attachments, newest first, paged. */
export type InboxList = ListResponse<Attachment>

/** Body of POST /books/{id}/attachments/{attachment_id}/file. */
export type FileAttachmentBody = S['FileAttachmentInput']

/** The parts of POST /books/{id}/attachments besides `file`. No target = my 待整理. */
export interface AttachmentUploadParts {
  /** Sent as one `application/json` part. */
  target?: AttachmentTarget
  /** UTC; a plain text part. */
  taken_at?: string
}

/** The parts of POST /books/{id}/photos besides `file`. Never with If-Match. */
export interface PhotoUploadParts {
  target: PhotoTarget
  photo: PhotoCredit
  taken_at?: string
}

/** The ids an entity lists for its files (`attachment_ids`, without 配图) or its pictures (`photo_ids`). */
export type AttachmentIds = readonly Id[]
