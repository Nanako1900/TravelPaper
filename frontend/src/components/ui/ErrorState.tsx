import { copy } from '@/copy'
import { errorText } from '@/lib/errors'
import { Button } from './Button'

interface ErrorStateProps {
  error: unknown
  onRetry?: () => void
  /** Lead sentence; defaults to "没能加载出来。" */
  title?: string
}

/** One Chinese sentence and "重试". The backend's message is never shown (ui.md §7). */
export function ErrorState({ error, onRetry, title = copy.error.loadFailed }: ErrorStateProps) {
  return (
    <div role="alert" className="flex flex-col gap-3 rounded-card border border-line bg-surface p-card">
      <p className="m-0 text-body font-semibold">{title}</p>
      <p className="m-0 text-secondary text-ink-2">{errorText(error)}</p>
      {onRetry && (
        <Button className="self-start" onClick={onRetry}>
          {copy.common.retry}
        </Button>
      )}
    </div>
  )
}
