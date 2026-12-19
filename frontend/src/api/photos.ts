import { useMutation, useQueryClient } from '@tanstack/react-query'
import { deleteAttachment, refreshAttachments } from './attachments'
import type { PhotoUploadFields } from './attachments.types'
import { apiUrl } from './client'
import type { Attachment } from './types'
import { upload } from './upload'

const enc = encodeURIComponent

export interface AddPhotoInput {
  file: File
  fields: PhotoUploadFields
  /** The version of the day, item or book the person saw: its photo changes with this. */
  targetVersion: number
}

/**
 * POST /books/{id}/photos (multipart). Sets the target's photo (Day.photo_id,
 * Item.cover_photo_id, Book.cover_photo_id); a photo it replaces goes to the
 * trash in the same change set. No source → 400.
 */
export async function addPhoto(bookId: string, input: AddPhotoInput) {
  const res = await upload<Attachment>({
    url: apiUrl(`/books/${enc(bookId)}/photos`),
    fields: { ...input.fields },
    file: input.file,
    ifMatch: input.targetVersion,
  })
  return { attachment: res.data, changeSetId: res.changeSetId }
}

export type PhotoWrite = { kind: 'add'; input: AddPhotoInput } | { kind: 'remove'; photo: Attachment }

/** Add, replace or remove a 配图. Refreshes the whole book: the target's photo field changed. */
export function usePhotoWrite(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (w: PhotoWrite): Promise<{ changeSetId: string | null }> =>
      w.kind === 'add' ? addPhoto(bookId, w.input) : deleteAttachment(bookId, w.photo),
    onSuccess: () => refreshAttachments(qc, bookId, true),
  })
}
