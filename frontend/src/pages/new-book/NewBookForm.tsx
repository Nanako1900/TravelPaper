import { zodResolver } from '@hookform/resolvers/zod'
import { useForm } from 'react-hook-form'
import { useCreateBook } from '@/api/books'
import type { Book } from '@/api/types'
import { Button, Card, Field, FormFields, inputClass } from '@/components/ui'
import { copy } from '@/copy'
import { errorText } from '@/lib/errors'
import { CompanionFields } from './CompanionFields'
import {
  CURRENCIES,
  currencyLabel,
  defaultValues,
  newBookSchema,
  toCreateBookInput,
  type NewBookValues,
} from './formSchema'
import { MoreSettings } from './MoreSettings'

const t = copy.newBook.form

/** Step 1: title, dates, settle currency; the rest is optional (product design §5.7). */
export function NewBookForm({ onCreated }: { onCreated: (book: Book) => void }) {
  const create = useCreateBook()
  const form = useForm<NewBookValues>({ resolver: zodResolver(newBookSchema), defaultValues })
  const { register, handleSubmit, formState } = form
  const errors = formState.errors

  const submit = handleSubmit((values) =>
    create.mutate(toCreateBookInput(values), { onSuccess: ({ book }) => onCreated(book) }),
  )

  return (
    <form noValidate onSubmit={submit} className="flex flex-col gap-5 px-page pb-10">
      <FormFields saving={create.isPending} className="flex flex-col gap-5">
        <Card as="section" aria-label={t.heading} className="flex flex-col gap-4">
          <Field label={t.titleLabel} error={errors.title?.message}>
            {(ids) => (
              <input
                {...ids}
                autoComplete="off"
                placeholder={t.titlePlaceholder}
                className={inputClass}
                {...register('title')}
              />
            )}
          </Field>
          <fieldset className="m-0 flex flex-col gap-1.5 border-0 p-0">
            <legend className="mb-1.5 p-0 text-secondary font-semibold text-ink-2">{t.datesLegend}</legend>
            <div className="grid grid-cols-2 gap-3">
              <Field label={t.startLabel} error={errors.start_date?.message}>
                {(ids) => <input {...ids} type="date" className={inputClass} {...register('start_date')} />}
              </Field>
              <Field label={t.endLabel} error={errors.end_date?.message}>
                {(ids) => <input {...ids} type="date" className={inputClass} {...register('end_date')} />}
              </Field>
            </div>
          </fieldset>
          <Field label={t.settleLabel} hint={t.settleHint} error={errors.settle_currency?.message}>
            {(ids) => (
              <select {...ids} className={inputClass} {...register('settle_currency')}>
                {CURRENCIES.map((c) => (
                  <option key={c} value={c}>
                    {currencyLabel(c)}
                  </option>
                ))}
              </select>
            )}
          </Field>
        </Card>
        <MoreSettings form={form} />
        <CompanionFields form={form} />
      </FormFields>
      {create.isError && (
        <p role="alert" className="m-0 text-secondary text-payable">
          {errorText(create.error)}
        </p>
      )}
      <Button type="submit" variant="primary" block busy={create.isPending}>
        {create.isPending ? t.submitting : t.submit}
      </Button>
    </form>
  )
}
