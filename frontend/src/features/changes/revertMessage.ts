import type { RevertResult } from '@/api/types'
import { copy } from '@/copy'

const t = copy.common.revert

/**
 * The toast after any "撤回". A revert answers per operation `reverted` or
 * `skipped` (changed since, data-model.md RevertResult); say so when some or
 * all of it was skipped. Every page that undoes uses this wording.
 */
export function revertMessage(res: Pick<RevertResult, 'results'>): string {
  const skipped = res.results.filter((r) => r.outcome === 'skipped').length
  if (skipped === 0) return t.done
  return skipped === res.results.length ? t.none : t.some
}
