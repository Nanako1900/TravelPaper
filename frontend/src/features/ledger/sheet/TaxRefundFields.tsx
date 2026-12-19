import { useWatch, type UseFormReturn } from 'react-hook-form'
import type { Member } from '@/api/types'
import { Button, Choice, Field, FieldGroup, inputClass } from '@/components/ui'
import { copy } from '@/copy'
import { formatMoney, minorToDecimalString, type MoneyBook } from '@/lib/money'
import { computedRefund, TAX_RATES, type ExpenseFormValues } from '../expenseForm'

const t = copy.ledger.sheet

interface Props {
  form: UseFormReturn<ExpenseFormValues>
  people: Member[]
  me: string
  book: MoneyBook
  /** The estimate was typed by hand: keep it when the price or rate changes. */
  estimateTouched: boolean
  onEstimateTouched: (touched: boolean) => void
}

/** 退税 fields (product design §6.8). The estimate follows the price and rate until it is typed by hand. */
export function TaxRefundFields({ form, people, me, book, estimateTouched, onEstimateTouched }: Props) {
  const { register, setValue, getValues, formState } = form
  const errors = formState.errors
  const v = useWatch({ control: form.control }) as ExpenseFormValues
  const computed = computedRefund(v)

  const follow = () => {
    if (estimateTouched) return
    const next = computedRefund(getValues())
    setValue('trEstimate', next ? minorToDecimalString(next.amount, next.currency) : '')
  }
  const useComputed = () => {
    onEstimateTouched(false)
    setValue('trEstimate', computed ? minorToDecimalString(computed.amount, computed.currency) : '')
  }

  return (
    <div className="flex flex-col gap-4 rounded-control border border-line p-3">
      <Field label={t.passport} hint={t.passportHint}>
        {(f) => (
          <select {...f} className={inputClass} {...register('trPassport')}>
            {people.map((m) => (
              <option key={m.id} value={m.id}>
                {m.id === me ? t.payerYou(m.name) : m.name}
              </option>
            ))}
          </select>
        )}
      </Field>
      <div className="flex gap-2">
        <Field className="flex-1" label={t.store} error={errors.trStore?.message}>
          {(f) => <input {...f} autoComplete="off" className={inputClass} {...register('trStore')} />}
        </Field>
        <Field className="w-40" label={t.purchaseDate} error={errors.trDate?.message}>
          {(f) => <input {...f} type="date" className={inputClass} {...register('trDate')} />}
        </Field>
      </div>
      <FieldGroup legend={t.taxRate}>
        <div className="flex gap-2">
          {TAX_RATES.map((r) => (
            <Choice
              key={r}
              type="radio"
              value={r}
              checked={v.trRate === r}
              label={t.taxRates[r]}
              {...register('trRate', { onChange: follow })}
            />
          ))}
        </div>
      </FieldGroup>
      <Field label={t.taxIncluded} error={errors.trIncluded?.message}>
        {(f) => (
          <input
            {...f}
            inputMode="decimal"
            autoComplete="off"
            className={inputClass}
            {...register('trIncluded', { onChange: follow })}
          />
        )}
      </Field>
      <div className="flex flex-col gap-1">
        <Field
          label={t.estimate}
          hint={computed ? t.estimateHint(formatMoney(computed, book)) : undefined}
          error={errors.trEstimate?.message}
        >
          {(f) => (
            <input
              {...f}
              inputMode="decimal"
              autoComplete="off"
              className={inputClass}
              {...register('trEstimate', { onChange: () => onEstimateTouched(true) })}
            />
          )}
        </Field>
        {estimateTouched && computed && (
          <Button variant="link" className="self-start" onClick={useComputed}>
            {t.useComputed}
          </Button>
        )}
      </div>
      <Field label={t.method} hint={t.methodHint} error={errors.trMethod?.message}>
        {(f) => <input {...f} autoComplete="off" className={inputClass} {...register('trMethod')} />}
      </Field>
    </div>
  )
}
