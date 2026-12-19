import { useId, type InputHTMLAttributes, type ReactNode } from 'react'
import { cn } from '@/lib/cn'

/** Spread onto the control: ties it to its label, hint and error. */
export interface FieldControlProps {
  id: string
  'aria-invalid': boolean
  'aria-describedby': string | undefined
}

function describedBy(hintId: string, errorId: string, hint: unknown, error: unknown): string | undefined {
  return [hint ? hintId : null, error ? errorId : null].filter(Boolean).join(' ') || undefined
}

function Hint({ id, children }: { id: string; children: ReactNode }) {
  return (
    <p id={id} className="m-0 text-label text-ink-3">
      {children}
    </p>
  )
}

function ErrorLine({ id, children }: { id: string; children: ReactNode }) {
  return (
    <p id={id} role="alert" className="m-0 text-secondary text-payable">
      {children}
    </p>
  )
}

interface FieldProps {
  label: ReactNode
  hint?: ReactNode
  error?: string
  className?: string
  /** Renders the control; spread the props onto it. */
  children: (control: FieldControlProps) => ReactNode
}

/**
 * Label above, the control, then its hint and error (ui.md §8: every input is
 * labelled and its error is linked). `aria-describedby` names the hint and the
 * error; `aria-invalid` is set while there is an error.
 *
 *   <Field label={t.title} error={errors.title?.message}>
 *     {(f) => <input {...f} className={inputClass} {...register('title')} />}
 *   </Field>
 */
export function Field({ label, hint, error, className, children }: FieldProps) {
  const id = useId()
  const hintId = `${id}-hint`
  const errorId = `${id}-error`
  return (
    <div className={cn('flex min-w-0 flex-col gap-1.5', className)}>
      <label htmlFor={id} className="text-secondary font-medium text-ink-2">
        {label}
      </label>
      {children({ id, 'aria-invalid': Boolean(error), 'aria-describedby': describedBy(hintId, errorId, hint, error) })}
      {hint && <Hint id={hintId}>{hint}</Hint>}
      {error && <ErrorLine id={errorId}>{error}</ErrorLine>}
    </div>
  )
}

interface FieldGroupProps {
  legend: ReactNode
  hint?: ReactNode
  error?: string
  className?: string
  children: ReactNode
}

/** Several fields or choices under one visible legend (a fieldset), with a linked hint and error. */
export function FieldGroup({ legend, hint, error, className, children }: FieldGroupProps) {
  const id = useId()
  const hintId = `${id}-hint`
  const errorId = `${id}-error`
  return (
    <fieldset
      className={cn('m-0 flex min-w-0 flex-col gap-1.5 border-0 p-0', className)}
      aria-describedby={describedBy(hintId, errorId, hint, error)}
    >
      <legend className="mb-1.5 p-0 text-secondary font-medium text-ink-2">{legend}</legend>
      {hint && <Hint id={hintId}>{hint}</Hint>}
      {children}
      {error && <ErrorLine id={errorId}>{error}</ErrorLine>}
    </fieldset>
  )
}

type ChoiceProps = {
  type: 'radio' | 'checkbox'
  checked: boolean
  label: ReactNode
} & Omit<InputHTMLAttributes<HTMLInputElement>, 'type' | 'checked'>

/**
 * A radio or checkbox shown as a 44px chip. Checked is a filled chip plus the
 * native control's own mark, so it is never shown by color alone.
 */
export function Choice({ type, checked, label, ...rest }: ChoiceProps) {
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
