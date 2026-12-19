import { z } from 'zod'
import type { PhotoOrigin, PhotoTargetType, PhotoUploadFields } from '@/api/attachments.types'
import { copy } from '@/copy'

const t = copy.photos.sheet

export const ORIGINS: PhotoOrigin[] = ['external', 'own', 'ai_generated']

export interface PhotoFormValues {
  origin: PhotoOrigin
  sourceName: string
  sourceUrl: string
  author: string
  license: string
}

const MAX = 80
const HTTP = /^https?:\/\/\S+$/i

/**
 * Every 配图 carries its source (product design §8.6): a name always, a web
 * address for a picture from the web. An AI picture is not passed off as the
 * real stay or sight (`isPlace`).
 */
export function photoSchema(isPlace: boolean) {
  return z
    .object({
      origin: z.enum(['external', 'own', 'ai_generated']),
      sourceName: z.string(),
      sourceUrl: z.string(),
      author: z.string(),
      license: z.string(),
    })
    .superRefine((v, ctx) => {
      const issue = (path: keyof PhotoFormValues, message: string) =>
        ctx.addIssue({ code: 'custom', path: [path], message })
      const name = v.sourceName.trim()
      const url = v.sourceUrl.trim()
      if (!name) issue('sourceName', t.sourceNameRequired)
      else if (name.length > MAX) issue('sourceName', t.tooLong)
      if (v.origin === 'external' && !url) issue('sourceUrl', t.sourceUrlRequired)
      else if (url && !HTTP.test(url)) issue('sourceUrl', t.sourceUrlInvalid)
      if (v.author.trim().length > MAX) issue('author', t.tooLong)
      if (v.license.trim().length > MAX) issue('license', t.tooLong)
      if (isPlace && v.origin === 'ai_generated') issue('origin', t.aiOnPlace)
    })
}

export function blankPhotoValues(myName: string): PhotoFormValues {
  return { origin: 'own', sourceName: t.ownSource(myName), sourceUrl: '', author: '', license: '' }
}

const opt = (s: string) => s.trim() || undefined

export function toPhotoFields(v: PhotoFormValues, target: { type: PhotoTargetType; id: string }): PhotoUploadFields {
  return {
    target_type: target.type,
    target_id: target.id,
    origin: v.origin,
    source_name: v.sourceName.trim(),
    source_url: opt(v.sourceUrl),
    author: opt(v.author),
    license: opt(v.license),
  }
}
