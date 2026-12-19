/**
 * ============================================================================
 *  TEMPORARY — official booking sites by `transport.booking_rule`.
 * ============================================================================
 *  The rules API (sale dates, official links, product design §5.6) is a later
 *  milestone. Until it lands, this page knows only the two keys in
 *  data-model.md's example. Delete this file when the rules API arrives.
 *  Site names are proper nouns, shown as written by the operators.
 */
export interface BookingSite {
  name: string
  url: string
}

const SITES: Record<string, BookingSite> = {
  'jp.smartex': { name: 'smartEX', url: 'https://smart-ex.jp/' },
  'jp.ekinet': { name: 'えきねっと', url: 'https://www.eki-net.com/' },
}

export function bookingSite(rule: string | null): BookingSite | null {
  return rule ? (SITES[rule] ?? null) : null
}
