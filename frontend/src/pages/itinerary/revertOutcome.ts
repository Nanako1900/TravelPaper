import { copy } from '@/copy'

/**
 * The toast after "撤回". The contract's RevertResult lists each op as
 * `reverted` or `skipped` (changed since). `useRevertChangeSet` is still typed
 * as returning a ChangeSet (changes.ts is being rewritten), so the body is read
 * defensively: anything without `results` counts as fully reverted.
 */
export function revertMessage(res: { data: unknown }): string {
  const results = (res.data as { results?: { outcome?: string }[] } | null)?.results
  if (!Array.isArray(results) || results.length === 0) return copy.itinerary.revert.done
  const skipped = results.filter((r) => r.outcome === 'skipped').length
  if (skipped === 0) return copy.itinerary.revert.done
  return skipped === results.length ? copy.itinerary.revert.none : copy.itinerary.revert.some
}
