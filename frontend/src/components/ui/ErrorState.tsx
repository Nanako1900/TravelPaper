import { useEffect, useRef, useState } from 'react'
import { copy } from '@/copy'
import { errorText } from '@/lib/errors'
import { Button } from './Button'

interface ErrorStateProps {
  error: unknown
  /** May return the refetch's promise: the button shows it is working until it settles. */
  onRetry?: () => unknown
  /** Lead sentence; defaults to "没能加载出来。" */
  title?: string
}

/** One Chinese sentence and "重试". The backend's message is never shown (ui.md §7). */
export function ErrorState({ error, onRetry, title = copy.error.loadFailed }: ErrorStateProps) {
  const [retrying, setRetrying] = useState(false)
  const alive = useRef(true)
  useEffect(() => {
    alive.current = true
    return () => {
      alive.current = false
    }
  }, [])
  const retry = () => {
    if (!onRetry) return
    setRetrying(true)
    // A refetch whose promise we were not given still shows a moment of "working".
    const done = Promise.resolve(onRetry()).then(
      () => new Promise((r) => setTimeout(r, 400)),
      () => undefined,
    )
    void done.finally(() => {
      if (alive.current) setRetrying(false)
    })
  }
  return (
    <div role="alert" className="flex flex-col gap-3 rounded-card border border-line bg-surface p-card">
      <p className="m-0 text-body font-semibold">{title}</p>
      <p className="m-0 text-secondary text-ink-2">{errorText(error)}</p>
      {onRetry && (
        <Button className="self-start" busy={retrying} onClick={retry}>
          {copy.common.retry}
        </Button>
      )}
    </div>
  )
}
