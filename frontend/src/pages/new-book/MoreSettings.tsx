import { useWatch, type UseFormReturn } from 'react-hook-form'
import { Field, inputClass } from '@/components/ui'
import { copy } from '@/copy'
import { CURRENCIES, currencyLabel, TIMEZONES, type NewBookValues } from './formSchema'

const t = copy.newBook.form

/**
 * 目的地时区 and 当地货币, collapsed: most books are Japan trips and keep the
 * defaults. Changing the local currency moves the settle currency along until
 * the user has picked one themselves.
 */
export function MoreSettings({ form }: { form: UseFormReturn<NewBookValues> }) {
  const { control, register, getFieldState, setValue, formState } = form
  const [timezone, local] = useWatch({ control, name: ['timezone', 'local_currency'] })

  return (
    <details className="group rounded-card border border-line bg-surface">
      <summary className="flex min-h-target cursor-pointer items-center justify-between gap-3 px-card text-[14px] font-semibold">
        <span>{t.more}</span>
        <span className="min-w-0 truncate text-secondary font-normal text-ink-3">
          {copy.newBook.timezones[timezone]} · {currencyLabel(local)}
        </span>
      </summary>
      <div className="flex flex-col gap-4 border-t border-divider p-card">
        <Field label={t.timezoneLabel} hint={t.timezoneHint} error={formState.errors.timezone?.message}>
          {(ids) => (
            <select {...ids} className={inputClass} {...register('timezone')}>
              {TIMEZONES.map((tz) => (
                <option key={tz} value={tz}>
                  {copy.newBook.timezones[tz]}
                </option>
              ))}
            </select>
          )}
        </Field>
        <Field label={t.localLabel} hint={t.localHint} error={formState.errors.local_currency?.message}>
          {(ids) => (
            <select
              {...ids}
              className={inputClass}
              {...register('local_currency', {
                onChange: (e: { target: { value: NewBookValues['local_currency'] } }) => {
                  if (!getFieldState('settle_currency').isDirty) setValue('settle_currency', e.target.value)
                },
              })}
            >
              {CURRENCIES.map((c) => (
                <option key={c} value={c}>
                  {currencyLabel(c)}
                </option>
              ))}
            </select>
          )}
        </Field>
      </div>
    </details>
  )
}
