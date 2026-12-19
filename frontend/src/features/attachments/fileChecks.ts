import { copy } from '@/copy'

/** Image and PDF only, 20 MB each (product design §8.5, §14). SVG is not accepted: it can carry script. */
export const MAX_FILE_BYTES = 20 * 1024 * 1024
export const ALLOWED_TYPES = [
  'image/jpeg',
  'image/png',
  'image/webp',
  'image/gif',
  'image/heic',
  'image/heif',
  'application/pdf',
] as const

/** `accept` for the file pickers. The check below still runs: a picker's filter is only a hint. */
export const ACCEPT_FILES = ALLOWED_TYPES.join(',')
export const ACCEPT_IMAGES = ALLOWED_TYPES.filter((t) => t.startsWith('image/')).join(',')

export const isPdf = (mime: string) => mime === 'application/pdf'

/** A plain sentence when the file cannot be uploaded, else null. */
export function checkFile(file: File, imagesOnly = false): string | null {
  const t = copy.attachments.check
  const allowed = (ALLOWED_TYPES as readonly string[]).includes(file.type)
  if (!allowed || (imagesOnly && !file.type.startsWith('image/'))) return t.type(file.name)
  if (file.size > MAX_FILE_BYTES) return t.size(file.name)
  if (file.size === 0) return t.empty(file.name)
  return null
}
