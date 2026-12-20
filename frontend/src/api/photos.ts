import { useMutation, useQueryClient } from '@tanstack/react-query'
import { deleteAttachment, refreshAttachments, takenAtOf } from './attachments'
import type { PhotoTarget, PhotoUploadParts } from './attachments.types'
import { apiUrl, request } from './client'
import type { Attachment, Id } from './types'
import { upload, type UploadPart } from './upload'

const enc = encodeURIComponent

/** openapi addPhoto: at most 6 配图 on one book cover, day or item. */
export const MAX_PHOTOS = 6

/**
 * POST /books/{id}/photos (multipart): `target` and `photo` as two
 * `application/json` parts, `taken_at` as text, then the file. No If-Match:
 * adding a picture never changes the target, it only joins its `photo_ids`
 * (the earliest stays the main one until someone picks another).
 */
export async function addPhoto(bookId: string, file: File, parts: PhotoUploadParts) {
  const form: UploadPart[] = [
    { name: 'target', json: parts.target },
    { name: 'photo', json: parts.photo },
  ]
  const takenAt = parts.taken_at ?? takenAtOf(file)
  if (takenAt) form.push({ name: 'taken_at', text: takenAt })
  const res = await upload<Attachment>({ url: apiUrl(`/books/${enc(bookId)}/photos`), parts: form, file })
  return { attachment: res.data, changeSetId: res.changeSetId }
}

/** Where the main picture is chosen: the entity's own PATCH, by its field. */
function primaryPatch(bookId: string, target: PhotoTarget, photoId: Id | null) {
  const book = `/books/${enc(bookId)}`
  if (target.type === 'book') return { path: book, body: { cover_photo_id: photoId } }
  if (target.type === 'day') return { path: `${book}/days/${enc(target.id)}`, body: { photo_id: photoId } }
  return { path: `${book}/items/${enc(target.id)}`, body: { cover_photo_id: photoId } }
}

/**
 * Pick the main 配图: PATCH the book (`cover_photo_id`), the day (`photo_id`)
 * or the item (`cover_photo_id`) with If-Match = the version the person saw.
 * null goes back to the default, the earliest picture.
 */
export async function setPrimaryPhoto(bookId: string, target: PhotoTarget, version: number, photoId: Id | null) {
  const { path, body } = primaryPatch(bookId, target, photoId)
  const res = await request<{ version: number }>(path, { method: 'PATCH', body, ifMatch: version })
  return { changeSetId: res.changeSetId }
}

export type PhotoWrite =
  | { kind: 'add'; file: File; parts: PhotoUploadParts }
  | { kind: 'remove'; photo: Attachment }
  | { kind: 'primary'; target: PhotoTarget; version: number; photoId: Id | null }

/** Add, remove or pick the main 配图. Refreshes the whole book: the target's `photo_ids` changed. */
export function usePhotoWrite(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (w: PhotoWrite): Promise<{ changeSetId: string | null }> => {
      if (w.kind === 'add') return addPhoto(bookId, w.file, w.parts)
      if (w.kind === 'remove') return deleteAttachment(bookId, w.photo)
      return setPrimaryPhoto(bookId, w.target, w.version, w.photoId)
    },
    onSuccess: () => refreshAttachments(qc, bookId, true),
  })
}
