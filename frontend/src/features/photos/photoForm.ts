import { z } from 'zod'
import type { PhotoOrigin, PhotoTarget, PhotoUploadParts } from '@/api/attachments.types'
import { copy } from '@/copy'

const t = copy.photos.sheet

export const ORIGINS: PhotoOrigin[] = ['own', 'external', 'ai_generated']

export interface PhotoFormValues {
  origin: PhotoOrigin
  sourceName: string
  sourceUrl: string
}

/** openapi PhotoSource: the source name 1–200 characters. */
const MAX = 200
const HTTPS = /^https:\/\/[^\s/@]+(\/\S*)?$/i

/**
 * Which fields a kind of picture asks for. A picture of our own asks for
 * nothing: the server credits the uploader and nobody sees a source under it.
 * One from elsewhere or made by an AI needs its source's name and its HTTPS
 * address (openapi PhotoSourceInput, 0.10.0).
 */
export function fieldsFor(origin: PhotoOrigin): { source: boolean } {
  return { source: origin !== 'own' }
}

/**
 * The credit of a 配图 (openapi PhotoSourceInput 0.10.0): `origin`, and for
 * a picture from elsewhere or an AI its source's name and HTTPS address. An
 * AI picture is not passed off as the real stay or sight (`isPlace`, rule
 * `photo_origin_restricted`).
 */
export function photoSchema(isPlace: boolean) {
  return z
    .object({
      origin: z.enum(['external', 'own', 'ai_generated']),
      sourceName: z.string(),
      sourceUrl: z.string(),
    })
    .superRefine((v, ctx) => {
      const issue = (path: keyof PhotoFormValues, message: string) =>
        ctx.addIssue({ code: 'custom', path: [path], message })
      if (isPlace && v.origin === 'ai_generated') issue('origin', t.aiOnPlace)
      if (!fieldsFor(v.origin).source) return
      const name = v.sourceName.trim()
      if (!name) issue('sourceName', t.sourceNameRequired)
      else if ([...name].length > MAX) issue('sourceName', t.tooLong)
      const url = v.sourceUrl.trim()
      if (!url) issue('sourceUrl', t.sourceUrlRequired)
      else if (!HTTPS.test(url)) issue('sourceUrl', t.sourceUrlInvalid)
    })
}

export function blankPhotoValues(): PhotoFormValues {
  return { origin: 'own', sourceName: '', sourceUrl: '' }
}

/** The `target` and `photo` JSON parts of POST /photos, trimmed. Our own picture sends only its origin. */
export function toPhotoParts(v: PhotoFormValues, target: PhotoTarget): PhotoUploadParts {
  const photo: PhotoUploadParts['photo'] = fieldsFor(v.origin).source
    ? { origin: v.origin, source_name: v.sourceName.trim(), source_url: v.sourceUrl.trim() }
    : { origin: v.origin }
  return { target: { type: target.type, id: target.id }, photo }
}
