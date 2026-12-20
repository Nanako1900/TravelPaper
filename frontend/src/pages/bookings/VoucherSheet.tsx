import type { Booking } from '@/api/types'
import { BottomSheet } from '@/components/ui'
import { copy } from '@/copy'
import { Attachments } from '@/features/attachments'

/** 传凭证 straight from a row of 预订清单: the booking's files, add and view (the same block as in 改). */
export function VoucherSheet({ booking, onClose }: { booking: Booking; onClose: () => void }) {
  return (
    <BottomSheet open onClose={onClose} title={copy.bookings.voucher.title(booking.title)}>
      <Attachments target={{ type: 'booking', id: booking.id }} attachmentIds={booking.attachment_ids} />
    </BottomSheet>
  )
}
