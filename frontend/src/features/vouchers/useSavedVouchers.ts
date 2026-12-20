import { useMemo, useSyncExternalStore } from 'react'
import { useMe } from '@/api/me'
import { onVouchersChange, voucherIndex } from './runtime'
import { openableOffline } from './vouchers'

/** Ids of the vouchers that open on this phone without a network, for the person logged in. */
export function useSavedVouchers(): Set<string> {
  const owner = useMe().data?.id ?? null
  const idx = useSyncExternalStore(onVouchersChange, voucherIndex, voucherIndex)
  return useMemo(() => openableOffline(idx, owner), [idx, owner])
}
