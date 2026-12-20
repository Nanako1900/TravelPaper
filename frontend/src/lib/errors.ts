import { isApiError, type ApiErrorCode } from '@/api/errors'
import { copy } from '@/copy'

/** The code to show for any thrown value. */
export function errorCode(err: unknown): ApiErrorCode {
  return isApiError(err) ? err.code : 'unknown'
}

/** The rule name of a 422 `rule_violation`, when it is one of openapi's `RuleName`s. */
export function ruleOf(err: unknown): keyof typeof copy.rules | null {
  if (!isApiError(err) || err.code !== 'rule_violation') return null
  const rule = err.details.rule
  return typeof rule === 'string' && Object.hasOwn(copy.rules, rule) ? (rule as keyof typeof copy.rules) : null
}

/**
 * Chinese sentence for any thrown value. Backend `message` is never used;
 * a rule violation says which rule (openapi `RuleName`), other errors their code.
 */
export function errorText(err: unknown): string {
  const rule = ruleOf(err)
  return rule ? copy.rules[rule] : copy.errors[errorCode(err)]
}

/** 401, 403 and 404 on a book all mean "send the user back to 我的旅书" (ui.md §7). */
export function isNoAccess(err: unknown): boolean {
  if (!isApiError(err)) return false
  return err.code === 'not_found' || err.code === 'forbidden' || err.code === 'unauthenticated'
}

export function isConflict(err: unknown): boolean {
  return isApiError(err) && err.code === 'version_conflict'
}
