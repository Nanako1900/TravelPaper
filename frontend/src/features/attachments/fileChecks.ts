import { copy } from '@/copy'

/**
 * What the server takes (openapi uploadAttachment): JPEG, PNG, static GIF,
 * WebP or PDF, 20 MiB each. SVG can carry script; HEIC is not listed, so the
 * picker leaves it out and phones hand over a JPEG instead.
 */
export const MAX_FILE_BYTES = 20 * 1024 * 1024
export const ALLOWED_TYPES = ['image/jpeg', 'image/png', 'image/webp', 'image/gif', 'application/pdf'] as const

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
