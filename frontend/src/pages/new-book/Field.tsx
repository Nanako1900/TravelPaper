import { useId, type ReactNode } from 'react'
import { cn } from '@/lib/cn'

export const inputClass =
  'min-h-target w-full min-w-0 rounded-control border border-line-strong bg-surface px-3 text-body text-ink aria-[invalid=true]:border-payable'

export interface FieldControlProps {
  id: string
  'aria-invalid': boolean
  'aria-describedby': string | undefined
}

interface FieldProps {
  label: ReactNode
  hint?: ReactNode
  error?: string
  className?: string
  /** Renders the control with the ids that tie it to its label, hint and error. */
  children: (control: FieldControlProps) => ReactNode
}

/** Label above, control, then a hint or the error (ui.md §8: errors are linked to their input). */
export function Field({ label, hint, error, className, children }: FieldProps) {
  const id = useId()
  const hintId = `${id}-hint`
  const errorId = `${id}-error`
  const describedBy = [error ? errorId : null, hint ? hintId : null].filter(Boolean).join(' ') || undefined
  return (
    <div className={cn('flex min-w-0 flex-col gap-1.5', className)}>
      <label htmlFor={id} className="text-secondary font-semibold text-ink-2">
        {label}
      </label>
      {children({ id, 'aria-invalid': Boolean(error), 'aria-describedby': describedBy })}
      {error && (
        <p id={errorId} role="alert" className="m-0 text-secondary text-payable">
          {error}
        </p>
      )}
      {hint && (
        <p id={hintId} className="m-0 text-label text-ink-3">
          {hint}
        </p>
      )}
    </div>
  )
}
