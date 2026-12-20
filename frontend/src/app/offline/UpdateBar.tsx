import { offlineMore } from '@/copy/offlineMore'

const t = offlineMore.update

/**
 * 「有新版本 · 刷新」: a small pill under the top edge, never in the way of
 * a sheet (sheets sit above it). Only a tap reloads; otherwise the new
 * version takes over at the next cold start (app/sw/boot.ts).
 */
export function UpdateBar({ onReload }: { onReload: () => void }) {
  return (
    <div className="pointer-events-none fixed inset-x-0 top-[calc(env(safe-area-inset-top)+54px)] z-30 flex justify-center print:hidden">
      <button
        type="button"
        onClick={onReload}
        className="pointer-events-auto flex min-h-target items-center gap-2 rounded-pill border border-line bg-surface/95 px-3 py-1 text-label text-ink-2 shadow-sm motion-safe:animate-toast-in"
      >
        {t.text}
        <span aria-hidden="true">·</span>
        <span className="font-medium text-accent">{t.reload}</span>
      </button>
    </div>
  )
}
