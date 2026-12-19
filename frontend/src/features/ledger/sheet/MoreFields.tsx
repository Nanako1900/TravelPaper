import { useWatch, type UseFormReturn } from 'react-hook-form'
import type { Member } from '@/api/types'
import { Field, inputClass } from '@/components/ui'
import { copy } from '@/copy'
import { formatMoney, parseMoney, type MoneyBook } from '@/lib/money'
import type { ExpenseFormValues } from '../expenseForm'

const t = copy.ledger.sheet

interface Props {
  form: UseFormReturn<ExpenseFormValues>
  people: Member[]
  me: string
  book: MoneyBook
}

/** 更多: a second payer and 实际扣款 — out of the way, since most expenses need neither (§6.2, §6.3). */
export function MoreFields({ form, people, me, book }: Props) {
  const { register, formState } = form
  const v = useWatch({ control: form.control }) as ExpenseFormValues
  const errors = formState.errors
  const total = v.amount.trim() ? parseMoney(v.amount, v.currency) : null
  const second = v.secondAmount.trim() ? parseMoney(v.secondAmount, v.currency) : null
  const firstName = people.find((m) => m.id === v.payer)
  const firstPays =
    v.secondPayer && total && second && second < total && firstName
      ? t.firstPays(
          v.payer === me ? copy.common.you : firstName.name,
          formatMoney({ amount: total - second, currency: v.currency }, book),
        )
      : null
  return (
    <div className="flex flex-col gap-4">
      {v.mode !== 'personal' && (
        <div className="flex flex-col gap-2">
          <div className="flex gap-2">
            <Field className="flex-1" label={t.secondPayer} error={errors.secondPayer?.message}>
              {(f) => (
                <select {...f} className={inputClass} {...register('secondPayer')}>
                  <option value="">{t.secondPayerNone}</option>
                  {people
                    .filter((m) => m.id !== v.payer)
                    .map((m) => (
                      <option key={m.id} value={m.id}>
                        {m.id === me ? t.payerYou(m.name) : m.name}
                      </option>
                    ))}
                </select>
              )}
            </Field>
            {v.secondPayer && (
              <Field className="flex-1" label={t.secondAmount} error={errors.secondAmount?.message}>
                {(f) => (
                  <input
                    {...f}
                    inputMode="decimal"
                    autoComplete="off"
                    className={inputClass}
                    {...register('secondAmount')}
                  />
                )}
              </Field>
            )}
          </div>
          {firstPays && <p className="m-0 text-secondary text-ink-2 tabular">{firstPays}</p>}
        </div>
      )}
      {v.currency !== v.settle && (
        <Field label={t.charged(v.settle)} hint={t.chargedHint} error={errors.charged?.message}>
          {(f) => (
            <input {...f} inputMode="decimal" autoComplete="off" className={inputClass} {...register('charged')} />
          )}
        </Field>
      )}
    </div>
  )
}
