import { zodResolver } from '@hookform/resolvers/zod'
import { useId } from 'react'
import { useForm } from 'react-hook-form'
import type { NewBooking } from '@/api/bookings'
import { BottomSheet, Button, Field, FormFields, inputClass, textareaClass } from '@/components/ui'
import { copy } from '@/copy'
import { addSchema, type AddValues } from './forms'

const f = copy.bookings.form

interface AddBookingSheetProps {
  busy: boolean
  /** A Chinese sentence from errorText, or null. */
  error: string | null
  onSubmit: (input: NewBooking) => void
  onClose: () => void
}

/** A booking that is not tied to an itinerary item, e.g. 办电话卡 (product design §5.2). */
export function AddBookingSheet({ busy, error, onSubmit, onClose }: AddBookingSheetProps) {
  const formId = useId()
  const { register, handleSubmit, formState } = useForm<AddValues>({
    resolver: zodResolver(addSchema),
    defaultValues: { title: '', due_date: '', note: '' },
  })
  const submit = (v: AddValues) =>
    onSubmit({ title: v.title.trim(), due_date: v.due_date || null, note: v.note.trim() || null })
  return (
    <BottomSheet
      open
      onClose={onClose}
      title={f.addTitle}
      footer={
        <Button type="submit" form={formId} variant="primary" block busy={busy}>
          {f.add}
        </Button>
      }
    >
      <form id={formId} noValidate onSubmit={handleSubmit(submit)}>
        <FormFields saving={busy} className="flex flex-col gap-3">
          <Field label={f.title} error={formState.errors.title?.message}>
            {(a11y) => <input {...a11y} autoComplete="off" className={inputClass} {...register('title')} />}
          </Field>
          <Field label={f.due}>
            {(a11y) => <input {...a11y} type="date" className={inputClass} {...register('due_date')} />}
          </Field>
          <Field label={f.note} error={formState.errors.note?.message}>
            {(a11y) => <textarea {...a11y} className={textareaClass} {...register('note')} />}
          </Field>
          {error && (
            <p role="alert" className="m-0 text-secondary text-payable">
              {error}
            </p>
          )}
        </FormFields>
      </form>
    </BottomSheet>
  )
}
