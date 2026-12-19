import type { ReactNode } from 'react'
import { cn } from '@/lib/cn'

/**
 * Small rounded label. The tone follows ui.md §3 strictly:
 *  attention — only "要处理" (待订、待出境确认、提醒)
 *  done      — only "办完了" (已订、已结清、已到账、新增)
 *  accent    — 修改 / 选中
 *  removed   — 删除
 *  neutral   — anything else (e.g. 定稿于 12/17)
 * The text itself must carry the meaning; color is a second channel only.
 */
export type StatusTone = 'attention' | 'done' | 'accent' | 'removed' | 'neutral'

const tones: Record<StatusTone, string> = {
  attention: 'bg-attention-soft text-attention',
  done: 'bg-done-soft text-done',
  accent: 'bg-accent-soft text-accent-strong',
  removed: 'bg-removed-soft text-removed',
  neutral: 'bg-muted text-ink-2',
}

export function StatusTag({
  tone,
  children,
  className,
}: {
  tone: StatusTone
  children: ReactNode
  className?: string
}) {
  return (
    <span
      className={cn(
        'inline-flex flex-none items-center rounded-tag px-2 py-1 text-label font-semibold',
        tones[tone],
        className,
      )}
    >
      {children}
    </span>
  )
}
