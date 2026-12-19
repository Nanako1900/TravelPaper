import { isApiError, type ApiErrorCode } from '@/api/errors'
import { copy } from '@/copy'

/** The code to show for any thrown value. */
export function errorCode(err: unknown): ApiErrorCode {
  return isApiError(err) ? err.code : 'unknown'
}

/** Chinese sentence for any thrown value. Backend `message` is never used. */
export function errorText(err: unknown): string {
  return copy.errors[errorCode(err)]
}

/** 401, 403 and 404 on a book all mean "send the user back to 我的旅书" (ui.md §7). */
export function isNoAccess(err: unknown): boolean {
  if (!isApiError(err)) return false
  return err.code === 'not_found' || err.code === 'forbidden' || err.code === 'unauthenticated'
}

export function isConflict(err: unknown): boolean {
  return isApiError(err) && err.code === 'version_conflict'
}
