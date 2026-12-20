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
 * The `photo` JSON part of POST /photos (openapi PhotoSourceInput, 0.7.0). A
 * picture I took myself may leave out its original address and licence; left
 * out, its source name and author become my name in the book. A picture from
 * the web or an AI still carries all four. The page still sends a source name,
 * author and licence for my own pictures (prefilled, editable).
 */
export type PhotoCredit = S['PhotoSourceInput']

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
