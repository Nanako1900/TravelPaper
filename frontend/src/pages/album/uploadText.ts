import { album, formatBytes } from '@/copy/album'
import { errorText } from '@/lib/errors'
import { ApiError } from '@/api/errors'
import type { UploadError, UploadItem } from '@/features/album/uploadTypes'

const q = album.queue
const opt = (n: number | undefined) => (n === undefined ? undefined : formatBytes(n))

/** The Chinese for why a photo stopped; codes the album knows get their own sentence. */
export function uploadErrorText(error: UploadError): string {
  switch (error.code) {
    case 'album_full':
      return q.error.album_full(opt(error.used), opt(error.limit))
    case 'payload_too_large':
      return q.error.payload_too_large(opt(error.size), opt(error.limit))
    case 'video_not_supported':
    case 'unsupported_album_file':
    case 'checksum_mismatch':
    case 'upload_reservation_limit':
    case 'book_archived':
      return q.error[error.code]
    default:
      return errorText(new ApiError(0, error.code, error.code))
  }
}

/** One line under a photo in the queue. `now` for the seconds left of a wait. */
export function uploadStatusText(item: UploadItem, now: number): string {
  const s = q.status
  switch (item.status) {
    case 'uploading':
      return s.uploading(item.size > 0 ? Math.min(99, Math.floor((item.loaded / item.size) * 100)) : 0)
    case 'skipped':
      return item.wasDeleted ? s.skippedDeleted : s.skipped
    case 'failed':
      return item.error ? uploadErrorText(item.error) : errorText(null)
    case 'waiting': {
      const w = item.wait
      if (!w) return s.queued
      const secs = w.until === null ? 0 : Math.max(1, Math.ceil((w.until - now) / 1000))
      if (w.reason === 'offline') return q.wait.offline
      if (w.reason === 'reservation') return q.wait.reservation
      return w.reason === 'busy' ? q.wait.busy(secs) : q.wait.network(secs)
    }
    default:
      return s[item.status]
  }
}
