import type { InputHTMLAttributes } from 'react'
import { copy } from '@/copy'
import { cn } from '@/lib/cn'
import { weekday } from '@/lib/time'
import { inputClass } from './fieldStyles'

type Props = Omit<InputHTMLAttributes<HTMLInputElement>, 'type' | 'value'> & {
  /** The current value (YYYY-MM-DD or ''), for the text shown; the input itself may stay uncontrolled. */
  value: string
}

function shown(value: string): string | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value)
  if (!m) return null
  return copy.ui.dateFull(Number(m[1]), Number(m[2]), Number(m[3]), weekday(value))
}

/**
 * A date field that reads the same on every phone: "2026年12月20日 周日",
 * not the system's "20 Dec 2026". The real `<input type="date">` lies
 * invisibly on top, so a tap still opens the phone's own date picker and
 * forms, labels and tests see a normal date input.
 *
 *   <Field label={t.date}>{(f) => <DateInput {...f} value={date} {...register('date')} />}</Field>
 */
export function DateInput({ value, className, ...rest }: Props) {
  const text = shown(value)
  return (
    <div className={cn('relative min-w-0', className)}>
      <input type="date" {...rest} className="peer absolute inset-0 z-10 h-full w-full cursor-pointer opacity-0" />
      <div
        aria-hidden="true"
        className={cn(
          inputClass,
          'flex items-center truncate peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-accent peer-aria-[invalid=true]:border-payable',
          !text && 'text-ink-3',
        )}
      >
        {text ?? copy.ui.dateEmpty}
      </div>
    </div>
  )
}
