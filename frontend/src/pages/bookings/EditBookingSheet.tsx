import { zodResolver } from '@hookform/resolvers/zod'
import { useId, useState } from 'react'
import { useForm } from 'react-hook-form'
import type { BookingWrite } from '@/api/bookings'
import type { Booking, Member } from '@/api/types'
import { BottomSheet, Button, Field, FormFields, inputClass, textareaClass } from '@/components/ui'
import { copy } from '@/copy'
import { Attachments } from '@/features/attachments'
import { editDefaults, editPatch, editSchema, sameContent, type EditValues } from './forms'
import { PaidFields } from './PaidFields'

const f = copy.bookings.form
const a = copy.bookings.actions

interface EditBookingSheetProps {
  booking: Booking
  me: string
  members: Member[]
  currencies: string[]
  busy: boolean
  /** `seen`: the booking as the sheet showed it, which is what the write is about. */
  onWrite: (seen: Booking, write: BookingWrite) => void
  onClose: () => void
}

/** The other writes a row has, besides its main button. */
function otherWrites(b: Booking, me: string): { write: BookingWrite; label: string }[] {
  const list: { write: BookingWrite; label: string }[] = []
  if (b.status === 'todo' && b.assignee_member_id === me) list.push({ write: { kind: 'unclaim' }, label: a.unclaim })
  if (b.status === 'todo') list.push({ write: { kind: 'drop' }, label: a.drop })
  else list.push({ write: { kind: 'reopen' }, label: a.reopen })
  list.push({ write: { kind: 'delete' }, label: a.delete })
  return list
}

/** Edit any field, or give up / drop / reopen / delete. Everything is undoable. */
export function EditBookingSheet({ booking, me, members, currencies, busy, onWrite, onClose }: EditBookingSheetProps) {
  const formId = useId()
  // The booking as the form was filled from it. `booking` moves on when the list is read again behind the
  // sheet: what I changed is measured against this, and its version is the one I saw. A newer version that
  // says the same (I added a file) is as good as seen.
  const [seen, setSeen] = useState(booking)
  if (booking.version > seen.version && sameContent(booking, seen)) setSeen(booking)
  // `busy` can also be a save from before this sheet was opened: that one does not lock it.
  const [sent, setSent] = useState(false)
  const { register, handleSubmit, formState } = useForm<EditValues>({
    resolver: zodResolver(editSchema),
    defaultValues: editDefaults(seen, currencies[0] ?? ''),
  })
  const submit = (v: EditValues) => {
    const patch = editPatch(seen, v)
    if (Object.keys(patch).length === 0) onClose()
    else {
      setSent(true)
      onWrite(seen, { kind: 'edit', patch })
    }
  }
  const active = members.filter((m) => m.status === 'active')
  const currencyOptions = [...new Set([...(seen.paid ? [seen.paid.currency] : []), ...currencies])]
  return (
    <BottomSheet
      open
      onClose={onClose}
      title={f.editTitle}
      footer={
        <Button type="submit" form={formId} variant="primary" block busy={busy}>
          {f.save}
        </Button>
      }
    >
      <form id={formId} noValidate onSubmit={handleSubmit(submit)}>
        <FormFields saving={busy && sent} className="flex flex-col gap-3">
          <Field label={f.title} error={formState.errors.title?.message}>
            {(x) => <input {...x} autoComplete="off" className={inputClass} {...register('title')} />}
          </Field>
          <Field label={f.assignee}>
            {(x) => (
              <select {...x} className={inputClass} {...register('assignee')}>
                <option value="">{f.nobody}</option>
                {active.map((m) => (
                  <option key={m.id} value={m.id}>
                    {m.id === me ? f.youSuffix(m.name) : m.name}
                  </option>
                ))}
              </select>
            )}
          </Field>
          <Field label={f.due}>
            {(x) => <input {...x} type="date" className={inputClass} {...register('due_date')} />}
          </Field>
          <Field label={f.freeCancel}>
            {(x) => <input {...x} type="date" className={inputClass} {...register('free_cancel_until')} />}
          </Field>
          {seen.status === 'booked' && (
            <PaidFields register={register} errors={formState.errors} currencies={currencyOptions} />
          )}
          <Field label={f.note} error={formState.errors.note?.message}>
            {(x) => <textarea {...x} className={textareaClass} {...register('note')} />}
          </Field>
        </FormFields>
      </form>
      <div className="mt-5 border-t border-divider pt-4">
        <Attachments target={{ type: 'booking', id: booking.id }} attachmentIds={booking.attachment_ids} />
      </div>
      <section aria-label={f.otherActions} className="mt-5 flex flex-wrap gap-2 border-t border-divider pt-4">
        {otherWrites(seen, me).map(({ write, label }) => (
          <Button key={write.kind} disabled={busy} onClick={() => onWrite(seen, write)}>
            {label}
          </Button>
        ))}
      </section>
    </BottomSheet>
  )
}
