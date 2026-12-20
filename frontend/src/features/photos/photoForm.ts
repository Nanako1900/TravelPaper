import { z } from 'zod'
import type { PhotoOrigin, PhotoTarget, PhotoUploadParts } from '@/api/attachments.types'
import { copy } from '@/copy'

const t = copy.photos.sheet

export const ORIGINS: PhotoOrigin[] = ['own', 'external', 'ai_generated']

export interface PhotoFormValues {
  origin: PhotoOrigin
  sourceName: string
  sourceUrl: string
  author: string
  license: string
}

/** openapi PhotoSource: source name, author and licence 1–200 characters each. */
const MAX = 200
const HTTPS = /^https:\/\/[^\s/@]+(\/\S*)?$/i

/** Which fields a kind of picture asks for. A picture I took needs no web address (PM decision). */
export function fieldsFor(origin: PhotoOrigin): { sourceUrl: boolean } {
  return { sourceUrl: origin !== 'own' }
}

/**
 * Every 配图 carries its source (product design §8.6, openapi PhotoSource):
 * a source name, an author and a licence always; the original HTTPS address
 * for a picture from the web or from an AI. An AI picture is not passed off as
 * the real stay or sight (`isPlace`, rule `photo_origin_restricted`).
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
      const required = (path: 'sourceName' | 'author' | 'license', missing: string) => {
        const value = v[path].trim()
        if (!value) issue(path, missing)
        else if ([...value].length > MAX) issue(path, t.tooLong)
      }
      required('sourceName', t.sourceNameRequired)
      required('author', t.authorRequired)
      required('license', t.licenseRequired)
      const url = v.sourceUrl.trim()
      if (fieldsFor(v.origin).sourceUrl && !url) issue('sourceUrl', t.sourceUrlRequired)
      else if (url && !HTTPS.test(url)) issue('sourceUrl', t.sourceUrlInvalid)
      if (isPlace && v.origin === 'ai_generated') issue('origin', t.aiOnPlace)
    })
}

/** What a picture of my own starts with: credited to me, all rights mine. */
export function ownDefaults(myName: string): Omit<PhotoFormValues, 'origin' | 'sourceUrl'> {
  return { sourceName: t.ownSource(myName), author: myName, license: t.ownLicense }
}

export function blankPhotoValues(myName: string): PhotoFormValues {
  return { origin: 'own', sourceUrl: '', ...ownDefaults(myName) }
}

/**
 * The credit fields after switching kind: my own defaults go when the picture
 * is not mine, and come back when it is and nothing else was typed.
 */
export function valuesForOrigin(v: PhotoFormValues, origin: PhotoOrigin, myName: string): PhotoFormValues {
  const own = ownDefaults(myName)
  const keys = ['sourceName', 'author', 'license'] as const
  const next = { ...v, origin }
  for (const k of keys) {
    if (origin !== 'own' && v[k] === own[k]) next[k] = ''
    if (origin === 'own' && !v[k].trim()) next[k] = own[k]
  }
  return next
}

/** The `target` and `photo` JSON parts of POST /photos, trimmed. */
export function toPhotoParts(v: PhotoFormValues, target: PhotoTarget): PhotoUploadParts {
  const url = v.sourceUrl.trim()
  return {
    target: { type: target.type, id: target.id },
    photo: {
      origin: v.origin,
      source_name: v.sourceName.trim(),
      author: v.author.trim(),
      license: v.license.trim(),
      ...(url ? { source_url: url } : {}),
    },
  }
}
