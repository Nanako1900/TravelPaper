import { describe, expect, it } from 'vitest'
import { API_ERROR_CODES, ApiError } from '@/api/errors'
import { copy } from '@/copy'
import { errorCode, errorText, isConflict, isNoAccess, ruleOf } from './errors'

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

  it('has a sentence for every rule in openapi RuleName, and says which rule was broken', () => {
    expect(Object.keys(copy.rules)).toHaveLength(42)
    for (const text of Object.values(copy.rules)) expect(text).toMatch(/[\u4e00-\u9fff]/)
    const err = new ApiError(422, 'rule_violation', 'rule violation', { rule: 'item_type_details_mismatch' })
    expect(errorText(err)).toBe(copy.rules.item_type_details_mismatch)
    expect(ruleOf(err)).toBe('item_type_details_mismatch')
  })

  it('words what openapi 0.12.0 and 0.13.0 added', () => {
    const rule = (name: string) => errorText(new ApiError(422, 'rule_violation', 'x', { rule: name }))
    expect(rule('storage_quota_exceeded')).toContain('上传空间不够')
    expect(rule('tax_included_exceeds_amount')).toBe('含税金额不能超过这笔账的金额。')
    expect(rule('receipt_exceeds_balance')).toContain('超过了现在还欠的数')
    expect(errorText(new ApiError(422, 'transfer_already_sent', 'x'))).toContain('已经有一笔已转在等确认')
  })

  it('falls back to the generic rule sentence for a rule it does not know', () => {
    const err = new ApiError(422, 'rule_violation', 'rule violation', { rule: 'something_new' })
    expect(errorText(err)).toBe(copy.errors.rule_violation)
    expect(ruleOf(err)).toBeNull()
  })

  it('knows method_not_allowed and unavailable', () => {
    expect(errorText(new ApiError(405, 'method_not_allowed', 'x'))).toBe(copy.errors.method_not_allowed)
    expect(errorText(new ApiError(503, 'unavailable', 'x'))).toBe(copy.errors.unavailable)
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
