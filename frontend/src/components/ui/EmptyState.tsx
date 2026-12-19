import type { ReactNode } from 'react'
import { copy } from '@/copy'
import { Button } from './Button'

interface EmptyStateProps {
  /** One sentence. */
  message: ReactNode
  /** "让 AI 填" — usually leads to the copyable prompt / connect-AI page. */
  onAskAi?: () => void
  /** "加一项" — manual entry. */
  onAdd?: () => void
}

/** One sentence plus the two ways in: let your AI fill it, or add one yourself (ui.md §6, product design §5.7). */
export function EmptyState({ message, onAskAi, onAdd }: EmptyStateProps) {
  return (
    <div className="flex flex-col gap-3 rounded-card border border-dashed border-line-strong bg-surface p-card">
      <p className="m-0 text-[14px] leading-[22px] text-ink-2">{message}</p>
      {(onAskAi || onAdd) && (
        <div className="flex gap-2">
          {onAskAi && (
            <Button variant="accent-outline" onClick={onAskAi}>
              {copy.common.askAi}
            </Button>
          )}
          {onAdd && <Button onClick={onAdd}>{copy.common.addOne}</Button>}
        </div>
      )}
    </div>
  )
}
