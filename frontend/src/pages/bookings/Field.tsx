import { useId, type ReactElement } from 'react'

export interface FieldA11y {
  id: string
  'aria-invalid': boolean
  'aria-describedby': string | undefined
}

interface FieldProps {
  label: string
  error?: string
  children: (a11y: FieldA11y) => ReactElement
}

/** A labelled input with its error linked (the DevLoginForm pattern, for several fields). */
export function Field({ label, error, children }: FieldProps) {
  const id = useId()
  const errorId = useId()
  return (
    <div className="flex flex-col gap-1.5">
      <label htmlFor={id} className="text-secondary text-ink-2">
        {label}
      </label>
      {children({ id, 'aria-invalid': Boolean(error), 'aria-describedby': error ? errorId : undefined })}
      {error && (
        <p id={errorId} role="alert" className="m-0 text-secondary text-payable">
          {error}
        </p>
      )}
    </div>
  )
}
