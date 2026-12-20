import type { RevertResult } from '@/api/types'
import { copy } from '@/copy'

const t = copy.common.revert

/**
 * The toast after any "撤回". A revert answers per operation `reverted` or
 * `skipped` (changed since, or the money settled since: openapi
 * RevertOpOutcome); say so when some or all of it was skipped. Every page that undoes uses this wording.
 */
export function revertMessage(res: Pick<RevertResult, 'results'>): string {
  const skipped = res.results.filter((r) => r.outcome === 'skipped')
  if (skipped.length === 0) return t.done
  const settled = skipped.some((r) => r.reason === 'settled')
  if (skipped.length === res.results.length) return settled ? t.noneSettled : t.none
  return settled ? t.someSettled : t.some
}
