import type { Booking, Item } from '@/api/types'
import { useAttachmentList, useOpenAttachment, useUploads } from '@/features/attachments'
import { voucherIds } from './detailFacts'

/** Where the detail's vouchers come from and go to; one instance for the section and the 看凭证 button. */
export function useItemVouchers(bookId: string, item: Item, booking: Booking | undefined) {
  const list = useAttachmentList(bookId, voucherIds(item, booking))
  // A new voucher goes where the booking keeps its files (预订清单 shows it, and it is kept on the
  // phone for offline use); an item with no booking keeps its own.
  const target = booking ? { type: 'booking' as const, id: booking.id } : { type: 'item' as const, id: item.id }
  const uploads = useUploads(bookId, { target, onUploaded: (a) => list.add(a.id) })
  const viewer = useOpenAttachment(bookId)
  return { list, uploads, viewer }
}

export type ItemVouchers = ReturnType<typeof useItemVouchers>

/** The 凭证 section's id: 看凭证 scrolls to it. */
export const VOUCHERS_ID = 'item-vouchers'
