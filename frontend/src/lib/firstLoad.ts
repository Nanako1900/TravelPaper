/**
 * A query loading for the first time: no answer yet and no failure yet.
 * Pages that wait for several answers before drawing (so nothing arrives late
 * and pushes the page) wait only for this. After a failure they draw, and the
 * block that failed shows its own error; waiting on `isPending` instead would
 * flip back to the skeleton each time that block retries on mount.
 */
export function firstLoad(q: { isPending: boolean; errorUpdateCount: number }): boolean {
  return q.isPending && q.errorUpdateCount === 0
}
