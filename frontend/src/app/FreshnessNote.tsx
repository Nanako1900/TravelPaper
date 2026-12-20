import { useQueryClient } from '@tanstack/react-query'
import { useCallback, useEffect, useState, useSyncExternalStore } from 'react'
import { copy } from '@/copy'
import { cn } from '@/lib/cn'
import { ageText, freshnessOf } from './localCache/freshness'

const t = copy.ui.freshness
/** A refresh that answers within this never shows the note. */
const SHOW_AFTER_MS = 400
/** The offline note steps aside after this; it comes back when the state changes. */
const OFFLINE_FOR_MS = 6000

/**
 * A small pill at the top while the page shows last launch's answers:
 * "正在更新 · 先显示 5 分钟前的内容", or, when that fetch fails,
 * "没连上网络 · 显示的是 5 分钟前的内容 · 重试". Floats over the page,
 * so nothing below moves when it comes and goes.
 */
export function FreshnessNote() {
  const client = useQueryClient()
  const cache = client.getQueryCache()
  const subscribe = useCallback((cb: () => void) => cache.subscribe(cb), [cache])
  const key = useSyncExternalStore(subscribe, () => {
    const f = freshnessOf(cache.getAll())
    return f ? `${f.kind}:${f.since}` : ''
  })
  const [visible, setVisible] = useState('')

  useEffect(() => {
    if (!key) {
      const id = window.setTimeout(() => setVisible(''), 0)
      return () => window.clearTimeout(id)
    }
    const show = window.setTimeout(() => setVisible(key), SHOW_AFTER_MS)
    const hide = key.startsWith('offline') ? window.setTimeout(() => setVisible(''), OFFLINE_FOR_MS) : undefined
    return () => {
      window.clearTimeout(show)
      if (hide) window.clearTimeout(hide)
    }
  }, [key])

  const [kind, since] = visible.split(':')
  const offline = kind === 'offline'
  const text = offline ? t.offline(ageText(Number(since))) : t.refreshing(ageText(Number(since)))
  const pill = cn(
    'flex items-center gap-2 rounded-pill border border-line bg-surface/95 px-3 py-1 text-label text-ink-2 shadow-sm motion-safe:animate-toast-in',
  )
  if (!visible) return null
  return (
    <div
      role="status"
      aria-live="polite"
      className="pointer-events-none fixed inset-x-0 top-[calc(env(safe-area-inset-top)+6px)] z-40 flex justify-center print:hidden"
    >
      {offline ? (
        // The whole pill is the retry button, so it is a full-size target.
        <button
          type="button"
          className={cn(pill, 'pointer-events-auto min-h-target')}
          onClick={() => void client.refetchQueries({ type: 'active' })}
        >
          {text}
          <span className="font-medium text-accent">{t.retry}</span>
        </button>
      ) : (
        <div className={pill}>{text}</div>
      )}
    </div>
  )
}
