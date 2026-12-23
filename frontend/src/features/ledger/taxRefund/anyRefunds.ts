import type { RefundSummary } from '@/api/types'

const any = (r: RefundSummary['mine']): boolean =>
  r.in_transit.amount > 0 || r.below_threshold.amount > 0 || r.missing_rate_count > 0 || r.unknown_threshold_count > 0

/** Is there any refund still to come, counted or not? */
export const anyRefunds = (r: RefundSummary): boolean => any(r.mine) || any(r.shared)
