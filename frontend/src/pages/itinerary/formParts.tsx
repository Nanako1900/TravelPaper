import { useId, type InputHTMLAttributes, type ReactNode } from 'react'
import { cn } from '@/lib/cn'

interface FieldIds {
  id: string
  describedBy: string | undefined
  invalid: boolean
}

interface FieldProps {
  label: string
  error?: string
  hint?: string
  children: (ids: FieldIds) => ReactNode
}

/** A labelled input with its hint and error linked by aria-describedby (ui.md §8). */
export function Field({ label, error, hint, children }: FieldProps) {
  const id = useId()
  const hintId = `${id}-hint`
  const errorId = `${id}-error`
  const describedBy = [hint ? hintId : null, error ? errorId : null].filter(Boolean).join(' ') || undefined
  return (
    <div className="flex flex-col gap-1.5">
      <label htmlFor={id} className="text-secondary font-medium text-ink-2">
        {label}
      </label>
      {children({ id, describedBy, invalid: Boolean(error) })}
      {hint && (
        <p id={hintId} className="m-0 text-label text-ink-3">
          {hint}
        </p>
      )}
      {error && (
        <p id={errorId} role="alert" className="m-0 text-secondary text-payable">
          {error}
        </p>
      )}
    </div>
  )
}

/** A group of radios or checkboxes with a visible legend. */
export function Group({ legend, error, children }: { legend: string; error?: string; children: ReactNode }) {
  const id = useId()
  return (
    <fieldset className="m-0 flex flex-col gap-1.5 border-0 p-0" aria-describedby={error ? id : undefined}>
      <legend className="mb-1.5 p-0 text-secondary font-medium text-ink-2">{legend}</legend>
      {children}
      {error && (
        <p id={id} role="alert" className="m-0 text-secondary text-payable">
          {error}
        </p>
      )}
    </fieldset>
  )
}

/** A radio or checkbox shown as a 44px chip; the checked state is a filled chip plus the native control. */
export function Choice({
  type,
  checked,
  label,
  ...rest
}: {
  type: 'radio' | 'checkbox'
  checked: boolean
  label: string
} & Omit<InputHTMLAttributes<HTMLInputElement>, 'type' | 'checked'>) {
  return (
    <label
      className={cn(
        'inline-flex min-h-target cursor-pointer items-center gap-2 rounded-control border px-3 text-[14px]',
        checked ? 'border-ink bg-ink text-white' : 'border-line-strong bg-surface text-ink',
      )}
    >
      <input type={type} checked={checked} className="h-4 w-4 accent-current" {...rest} />
      {label}
    </label>
  )
}
