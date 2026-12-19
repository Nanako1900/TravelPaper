import type { ReactNode } from 'react'
import type { ItemTime } from '@/api/types'
import { cn } from '@/lib/cn'
import { formatItemTime } from '@/lib/time'

interface TimelineRowProps {
  time: ItemTime
  title: ReactNode
  note?: ReactNode
  /** Status tags, e.g. <StatusTag tone="attention">待订</StatusTag>. */
  tags?: ReactNode
  /** Small image for highlighted items (配图). */
  media?: ReactNode
  /** Check hints about this item (检查提示), under the row. */
  hints?: ReactNode
  /** Makes the whole row a button that opens the edit sheet. */
  onOpen?: () => void
  /** The item open on the right (wide itinerary): tinted, and aria-current on the button. */
  selected?: boolean
  /** compact = the Today preview (no divider padding, 14px title). */
  density?: 'default' | 'compact'
  /** `li` when the rows are a list. */
  as?: 'div' | 'li'
}

/** Left: the time; right: title, note, tags, optional image (ui.md §6 时间线的一条). */
export function TimelineRow({
  time,
  title,
  note,
  tags,
  media,
  hints,
  onOpen,
  selected = false,
  density = 'default',
  as: Root = 'div',
}: TimelineRowProps) {
  const t = formatItemTime(time)
  const isClock = time.kind === 'exact' || time.kind === 'range'
  const body = (
    <>
      <div className="flex w-[52px] flex-none flex-col gap-px">
        <span className={cn(isClock ? 'tabular text-body font-semibold' : 'pt-px text-secondary text-ink-3')}>
          {t.primary}
        </span>
        {t.secondary && <span className="tabular text-nav text-ink-3">{t.secondary}</span>}
      </div>
      <div className="flex min-w-0 flex-1 flex-col gap-1 text-left">
        <span className={cn(density === 'compact' ? 'text-[14px] leading-[21px]' : 'text-body font-medium')}>
          {title}
        </span>
        {note && <span className="text-secondary text-ink-3">{note}</span>}
        {tags && <span className="flex flex-wrap gap-1.5">{tags}</span>}
        {media}
      </div>
    </>
  )
  const rowClass = cn('flex w-full gap-3.5', density === 'default' && 'py-[13px]')
  const row = onOpen ? (
    <button
      type="button"
      onClick={onOpen}
      aria-current={selected ? 'true' : undefined}
      className={cn(rowClass, 'bg-transparent px-0 text-ink')}
    >
      {body}
    </button>
  ) : (
    <div className={rowClass}>{body}</div>
  )
  return (
    <Root
      className={cn(
        density === 'default' && 'border-b border-divider last:border-b-0',
        selected && '-mx-4 bg-accent-soft px-4',
      )}
    >
      {row}
      {hints && <div className="flex flex-col gap-2 pb-3">{hints}</div>}
    </Root>
  )
}
