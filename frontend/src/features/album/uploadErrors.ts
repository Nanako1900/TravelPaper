import { isApiError } from '@/api/errors'
import type { UploadError, WaitReason } from './uploadTypes'

/** How often a photo is tried again by itself after no answer or a server error. */
export const MAX_AUTO_TRIES = 5
/** 2 s, 5 s, 15 s, 30 s, 60 s. */
const BACKOFF_MS = [2_000, 5_000, 15_000, 30_000, 60_000]
/** Without Retry-After, a busy server is asked again after 5 s; never wait longer than 2 minutes. */
const BUSY_DEFAULT_S = 5
const BUSY_MAX_S = 120

export type Step = 'register' | 'content' | 'preview' | 'complete'

export type Outcome =
  /** Try again by itself after `ms` (null: when the network comes back / a slot frees up). */
  | { kind: 'wait'; reason: WaitReason; ms: number | null; countsAsTry: boolean }
  /** The registration is gone (cleaned after 24 h): register again at once. */
  | { kind: 'reregister' }
  /** The server is missing (part of) the original: send it again. */
  | { kind: 'resend' }
  | { kind: 'fail'; error: UploadError; retryable: boolean; cancelRegistration?: boolean }
  | { kind: 'aborted' }

export function backoffMs(tries: number): number {
  return BACKOFF_MS[Math.min(Math.max(tries - 1, 0), BACKOFF_MS.length - 1)]!
}

function num(v: unknown): number | undefined {
  return typeof v === 'number' && Number.isFinite(v) ? v : undefined
}

/**
 * What to do after an upload step failed (api.md 图册错误码补充). `tries` is
 * how many automatic tries this photo has had so far, `online` whether the
 * browser thinks it has a network.
 */
export function classify(err: unknown, step: Step, tries: number, online: boolean): Outcome {
  if (err instanceof DOMException && err.name === 'AbortError') return { kind: 'aborted' }
  if (!isApiError(err)) return { kind: 'fail', error: { code: 'unknown' }, retryable: true }
  const transient = (): Outcome =>
    tries >= MAX_AUTO_TRIES
      ? { kind: 'fail', error: { code: err.code }, retryable: true }
      : { kind: 'wait', reason: 'network', ms: backoffMs(tries + 1), countsAsTry: true }
  switch (err.code) {
    case 'network':
      if (!online) return { kind: 'wait', reason: 'offline', ms: null, countsAsTry: false }
      return transient()
    case 'internal':
    case 'unavailable':
    case 'unknown':
      return transient()
    case 'rate_limited':
    case 'album_busy':
    case 'upload_in_progress': {
      const s = Math.min(num(err.details.retry_after) ?? BUSY_DEFAULT_S, BUSY_MAX_S)
      return { kind: 'wait', reason: 'busy', ms: s * 1000, countsAsTry: false }
    }
    case 'upload_reservation_limit':
      return { kind: 'wait', reason: 'reservation', ms: null, countsAsTry: false }
    case 'checksum_mismatch':
      return tries >= 2 ? { kind: 'fail', error: { code: err.code }, retryable: true } : { kind: 'resend' }
    case 'not_found':
      // The registration was cleaned up (24 h) or cancelled elsewhere: start over with the same bytes.
      return step === 'register' ? { kind: 'fail', error: { code: err.code }, retryable: true } : { kind: 'reregister' }
    case 'album_full':
      return {
        kind: 'fail',
        error: { code: err.code, used: num(err.details.used_bytes), limit: num(err.details.limit_bytes) },
        retryable: true,
      }
    case 'payload_too_large':
      return {
        kind: 'fail',
        error: { code: err.code, size: num(err.details.size), limit: num(err.details.limit_bytes) },
        retryable: false,
      }
    case 'unsupported_album_file':
    case 'video_not_supported':
      // The registration stays after a refused PUT: cancel it so it does not hold the quota.
      return { kind: 'fail', error: { code: err.code }, retryable: false, cancelRegistration: step !== 'register' }
    case 'invalid_request':
    case 'book_archived':
    case 'forbidden':
      return { kind: 'fail', error: { code: err.code }, retryable: false }
    default:
      return { kind: 'fail', error: { code: err.code }, retryable: true }
  }
}
