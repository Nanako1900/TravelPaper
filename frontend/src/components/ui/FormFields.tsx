import { useLayoutEffect, useRef, type ReactNode } from 'react'
import { cn } from '@/lib/cn'

interface FormFieldsProps {
  /** Its save is on the way (the form's own, not another write). */
  saving: boolean
  /** Cannot be changed at all, e.g. the book is archived. */
  disabled?: boolean
  className?: string
  children: ReactNode
}

/**
 * The fields of a form that saves. Locked while the save is on the way: what I changed then would not be
 * in what was sent, and the form would close and say 已保存 all the same. Afterwards the field I was in has
 * the focus again (browsers take it from a disabled one), so I can go on after an error or a conflict.
 */
export function FormFields({ saving, disabled = false, className, children }: FormFieldsProps) {
  const fields = useRef<HTMLFieldSetElement>(null)
  const wasIn = useRef<HTMLElement | null>(null)
  useLayoutEffect(() => {
    const now = document.activeElement
    if (saving) wasIn.current = now instanceof HTMLElement && fields.current?.contains(now) ? now : null
    else {
      if (now === document.body) wasIn.current?.focus()
      wasIn.current = null
    }
  }, [saving])
  return (
    <fieldset
      ref={fields}
      disabled={disabled || saving}
      className={cn('m-0 min-w-0 border-0 p-0', className, saving && 'opacity-60')}
    >
      {children}
    </fieldset>
  )
}
