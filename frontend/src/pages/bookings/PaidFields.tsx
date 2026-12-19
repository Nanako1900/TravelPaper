import type { FieldErrors, UseFormRegister } from 'react-hook-form'
import { copy } from '@/copy'
import { Field } from './Field'
import { inputClass } from './fieldStyles'

const f = copy.bookings.form

interface PaidValues {
  amount: string
  currency: string
  confirmation_no: string
}

interface PaidFieldsProps<T extends PaidValues> {
  register: UseFormRegister<T>
  errors: FieldErrors<T>
  currencies: string[]
}

/** 实付金额 + 币种 + 确认号, shared by "标为已订" and the edit sheet of a booked row. */
export function PaidFields<T extends PaidValues>({ register, errors, currencies }: PaidFieldsProps<T>) {
  // The generic form only ever carries these three fields under these names.
  const reg = register as unknown as UseFormRegister<PaidValues>
  const errs = errors as FieldErrors<PaidValues>
  return (
    <>
      <div className="flex gap-2">
        <div className="min-w-0 flex-1">
          <Field label={f.paid} error={errs.amount?.message}>
            {(a11y) => (
              <input {...a11y} inputMode="decimal" autoComplete="off" className={inputClass} {...reg('amount')} />
            )}
          </Field>
        </div>
        <div className="w-28">
          <Field label={f.currency}>
            {(a11y) => (
              <select {...a11y} className={inputClass} {...reg('currency')}>
                {currencies.map((c) => (
                  <option key={c} value={c}>
                    {c}
                  </option>
                ))}
              </select>
            )}
          </Field>
        </div>
      </div>
      <Field label={f.confirmationNo} error={errs.confirmation_no?.message}>
        {(a11y) => <input {...a11y} autoComplete="off" className={inputClass} {...reg('confirmation_no')} />}
      </Field>
    </>
  )
}
