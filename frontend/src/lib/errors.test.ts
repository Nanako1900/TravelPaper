import { describe, expect, it } from 'vitest'
import { API_ERROR_CODES, ApiError } from '@/api/errors'
import { copy } from '@/copy'
import { errorCode, errorText, isConflict, isNoAccess } from './errors'

describe('errorText', () => {
  it('has Chinese for every contract error code', () => {
    for (const code of API_ERROR_CODES) {
      expect(copy.errors[code]).toMatch(/[\u4e00-\u9fff]/)
    }
  })

  it('never shows the backend message', () => {
    const err = new ApiError(409, 'version_conflict', 'version conflict: row 42 secret detail')
    expect(errorText(err)).toBe(copy.errors.version_conflict)
    expect(errorText(err)).not.toContain('secret')
  })

  it('treats anything that is not an ApiError as unknown', () => {
    expect(errorCode(new Error('boom'))).toBe('unknown')
    expect(errorText('boom')).toBe(copy.errors.unknown)
  })
})

describe('classifiers', () => {
  it('sends 401/403/404 back home', () => {
    expect(isNoAccess(new ApiError(404, 'not_found', 'x'))).toBe(true)
    expect(isNoAccess(new ApiError(403, 'forbidden', 'x'))).toBe(true)
    expect(isNoAccess(new ApiError(401, 'unauthenticated', 'x'))).toBe(true)
    expect(isNoAccess(new ApiError(403, 'human_only', 'x'))).toBe(false)
    expect(isNoAccess(new ApiError(500, 'internal', 'x'))).toBe(false)
  })

  it('recognises conflicts', () => {
    expect(isConflict(new ApiError(409, 'version_conflict', 'x'))).toBe(true)
    expect(isConflict(new ApiError(409, 'book_archived', 'x'))).toBe(false)
  })
})
