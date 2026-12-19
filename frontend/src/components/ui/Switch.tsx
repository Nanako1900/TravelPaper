import { useId, type ReactNode } from 'react'
import { cn } from '@/lib/cn'

interface SwitchProps {
  checked: boolean
  onChange: (next: boolean) => void
  /** Visible label. Required: a switch is never unlabeled (ui.md §6, §8). */
  label: ReactNode
  description?: ReactNode
  disabled?: boolean
}

/**
 * A labelled on/off switch. Native <button role="switch">, so Space and Enter
 * work and the state is announced via aria-checked. The track shows the state
 * with position as well as color.
 */
export function Switch({ checked, onChange, label, description, disabled = false }: SwitchProps) {
  const labelId = useId()
  const descId = useId()
  return (
    <div className="flex items-center gap-3">
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span id={labelId} className="text-[14px] font-medium">
          {label}
        </span>
        {description && (
          <span id={descId} className="text-label text-ink-3">
            {description}
          </span>
        )}
      </div>
      <button
        type="button"
        role="switch"
        aria-checked={checked}
        aria-labelledby={labelId}
        aria-describedby={description ? descId : undefined}
        disabled={disabled}
        onClick={() => onChange(!checked)}
        className="flex h-target w-[52px] flex-none items-center rounded-pill disabled:opacity-50"
      >
        <span
          className={cn(
            'flex h-[30px] w-[52px] items-center rounded-[15px] p-[3px] transition-colors',
            checked ? 'justify-end bg-accent' : 'justify-start bg-line-strong',
          )}
        >
          <span className="h-6 w-6 rounded-full bg-white" />
        </span>
      </button>
    </div>
  )
}
