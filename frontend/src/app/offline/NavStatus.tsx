import { loginUrl } from '@/api/me'
import { offlineMore } from '@/copy/offlineMore'
import { useReachable } from '@/lib/network'
import { syncOutboxNow, useOutboxSummary } from '@/lib/outboxSummary'

const t = offlineMore.status

/** The line makes the bottom bar taller: what floats above the bar (记一笔, 拍一张, the undo toast) moves up by --nav-status-h. */
function liftFloating(el: HTMLElement | null) {
  if (!el) return
  const root = document.documentElement
  const lift = () => root.style.setProperty('--nav-status-h', `${el.offsetHeight}px`)
  const observer = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(lift)
  observer?.observe(el)
  return () => {
    observer?.disconnect()
    root.style.removeProperty('--nav-status-h')
  }
}

/**
 * The one quiet line about the network, on top of the bottom tabs (so on
 * every book page, and nowhere else): 离线, how many expenses wait to be
 * sent, 现在同步, or that sending waits for a login. Nothing when all is well.
 */
export function NavStatus() {
  const reachable = useReachable()
  const { count, syncing, needsLogin } = useOutboxSummary()
  if (reachable && count === 0) return null
  const parts = [!reachable && t.offline, count > 0 && t.pending(count), !reachable && count === 0 && t.offlineReading]
  const words = parts.filter(Boolean).join(' · ')
  let action = null
  if (needsLogin)
    action = (
      <a href={loginUrl(window.location.pathname)} className="font-medium">
        {t.login}
      </a>
    )
  else if (reachable && count > 0)
    action = syncing ? (
      <span>{t.syncing}</span>
    ) : (
      <button type="button" onClick={syncOutboxNow} className="min-h-8 font-medium text-accent">
        {t.syncNow}
      </button>
    )
  return (
    <p
      ref={liftFloating}
      role="status"
      className="m-0 flex min-h-7 w-full items-center justify-center gap-2 px-2 text-label text-ink-3 tabular"
    >
      <span>{needsLogin ? `${words} · ${t.needsLogin}` : words}</span>
      {action}
    </p>
  )
}
