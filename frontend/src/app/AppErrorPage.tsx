import { useEffect } from 'react'
import { useRouteError } from 'react-router'
import { Button } from '@/components/ui'
import { copy } from '@/copy'

const t = copy.ui.appError

/**
 * Anything that broke while drawing a page, most often a page's code that is
 * gone after an update. Opened from the home screen there is no browser reload,
 * so this page has its own; a full load (not a link) also fetches the new code.
 */
export function AppErrorPage() {
  const error = useRouteError()
  useEffect(() => {
    console.error(error)
  }, [error])
  return (
    <main className="mx-auto flex min-h-dvh w-full max-w-content flex-col justify-center gap-4 bg-ground px-page pb-[max(40px,env(safe-area-inset-bottom))]">
      <h1 className="m-0 text-title font-bold">{t.title}</h1>
      <p className="m-0 text-body text-ink-2">{t.body}</p>
      <div className="flex flex-wrap gap-2 pt-2">
        <Button variant="primary" onClick={() => window.location.reload()}>
          {t.reload}
        </Button>
        <Button onClick={() => window.location.assign('/')}>{t.home}</Button>
      </div>
    </main>
  )
}
