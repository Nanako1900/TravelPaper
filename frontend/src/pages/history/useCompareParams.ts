import { useSearchParams } from 'react-router'

export interface CompareParams {
  /** A snapshot id; undefined = the 定稿 (or the earliest version). */
  from: string | undefined
  /** A snapshot id or `now`. */
  to: string
  ai: boolean
  /** Show one day only (from the itinerary's drift line). */
  day: string | undefined
}

/**
 * The comparison on screen lives in the URL (`?from=&to=&ai=1&day=`), so
 * 动态 and the itinerary can link straight to it and Back works.
 */
export function useCompareParams(): [CompareParams, (next: Partial<CompareParams>) => void] {
  const [params, setParams] = useSearchParams()
  const current: CompareParams = {
    from: params.get('from') ?? undefined,
    to: params.get('to') ?? 'now',
    ai: params.get('ai') === '1',
    day: params.get('day') ?? undefined,
  }
  const update = (next: Partial<CompareParams>) => {
    const merged = { ...current, ...next }
    const out = new URLSearchParams()
    if (merged.from) out.set('from', merged.from)
    if (merged.to !== 'now') out.set('to', merged.to)
    if (merged.ai) out.set('ai', '1')
    if (merged.day) out.set('day', merged.day)
    setParams(out, { replace: true, preventScrollReset: true })
  }
  return [current, update]
}
