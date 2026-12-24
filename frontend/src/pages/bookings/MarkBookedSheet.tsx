import { zodResolver } from '@hookform/resolvers/zod'
import { useId, useState } from 'react'
import { Controller, useForm } from 'react-hook-form'
import type { Booking } from '@/api/types'
import { BottomSheet, Button, Switch } from '@/components/ui'
import { copy } from '@/copy'
import { markBody, markSchema, sameContent, type MarkValues } from './forms'
import { PaidFields } from './PaidFields'

const f = copy.bookings.form

interface MarkBookedSheetProps {
  booking: Booking
  currencies: string[]
  busy: boolean
  /** `seen`: the booking as it was when the sheet opened, which is what I marked. */
  onSubmit: (seen: Booking, body: ReturnType<typeof markBody>) => void
  onClose: () => void
}

/** "标为已订", with the paid amount and confirmation number (both optional). */
export function MarkBookedSheet({ booking, currencies, busy, onSubmit, onClose }: MarkBookedSheetProps) {
  const formId = useId()
  // As in EditBookingSheet: what they changed behind the sheet is asked about, not written over. That it is
  // in the ledger by now counts too, or 记到账本 would record it twice.
  const [seen, setSeen] = useState(booking)
  if (booking.version > seen.version && booking.expense_id === seen.expense_id && sameContent(booking, seen))
    setSeen(booking)
  const { register, handleSubmit, formState, control } = useForm<MarkValues>({
    resolver: zodResolver(markSchema),
    defaultValues: { amount: '', currency: currencies[0] ?? '', confirmation_no: '', record_expense: false },
  })
  return (
    <BottomSheet
      open
      onClose={onClose}
      title={f.markTitle(seen.title)}
      footer={
        <Button type="submit" form={formId} variant="primary" block busy={busy}>
          {f.markSubmit}
        </Button>
      }
    >
      <form
        id={formId}
        noValidate
        className="flex flex-col gap-3"
        onSubmit={handleSubmit((v) => onSubmit(seen, markBody(v)))}
      >
        <p className="m-0 text-secondary text-ink-2">{f.markHint}</p>
        <PaidFields register={register} errors={formState.errors} currencies={currencies} />
        <Controller
          control={control}
          name="record_expense"
          render={({ field }) => (
            <Switch
              checked={field.value}
              onChange={field.onChange}
              label={copy.ledger.entry.fromBooking}
              description={copy.ledger.entry.fromBookingHint}
            />
          )}
        />
      </form>
    </BottomSheet>
  )
}
