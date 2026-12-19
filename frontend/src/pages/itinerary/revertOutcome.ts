import type { RevertResult } from '@/api/changes'
import { copy } from '@/copy'

/**
 * The toast after "撤回". The contract's RevertResult lists each op as
 * `reverted` or `skipped` (changed since); say so when some or all were skipped.
 */
export function revertMessage(res: Pick<RevertResult, 'results'>): string {
  const { results } = res
  if (results.length === 0) return copy.itinerary.revert.done
  const skipped = results.filter((r) => r.outcome === 'skipped').length
  if (skipped === 0) return copy.itinerary.revert.done
  return skipped === results.length ? copy.itinerary.revert.none : copy.itinerary.revert.some
}
