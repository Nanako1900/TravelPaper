import { useId, useState } from 'react'
import { Link } from 'react-router'
import { useDayCompleteness } from '@/api/completeness'
import type { Item } from '@/api/types'
import { routes } from '@/app/paths'
import { completeness as t } from '@/copy/completeness'
import { cn } from '@/lib/cn'
import { DAY_HEAD_ID } from './DayHeader'
import { gapLines, type GapLine } from './gapLines'

interface Props {
  bookId: string
  date: string
  items: Item[]
  onEditDay: () => void
  onAddItem: () => void
}

const lineClass =
  'flex min-h-target w-full items-center justify-between gap-3 py-1.5 text-left text-secondary text-ink-2'
const arrow = (
  <span aria-hidden="true" className="flex-none text-ink-3">
    ›
  </span>
)

function GapRow({ line, onEditDay, onAddItem }: { line: GapLine } & Pick<Props, 'onEditDay' | 'onAddItem'>) {
  const target = line.target
  if (target.kind === 'link') {
    return (
      <Link to={target.to} className={cn(lineClass, 'no-underline hover:underline')}>
        <span>{line.text}</span>
        {arrow}
      </Link>
    )
  }
  const act =
    target.kind === 'editDay'
      ? onEditDay
      : target.kind === 'addItem'
        ? onAddItem
        : () => document.getElementById(DAY_HEAD_ID)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  return (
    <button type="button" className={cn(lineClass, 'bg-transparent px-0 hover:underline')} onClick={act}>
      <span>{line.text}</span>
      {arrow}
    </button>
  )
}

/**
 * 这一天还缺什么: one quiet line under the day's head, folded by default, that
 * opens into the gaps the server's check finds (the same as the AI's
 * check_book), each leading to where it is filled. Nothing at all when the day
 * is complete, while it loads, or when the check cannot be read: it is a hint.
 */
export function DayGaps({ bookId, date, items, onEditDay, onAddItem }: Props) {
  const gaps = useDayCompleteness(bookId, date)
  const [open, setOpen] = useState(false)
  const listId = useId()
  const issues = gaps.data ?? []
  if (issues.length === 0) return null
  const lines = gapLines(bookId, date, issues, items)
  return (
    <section aria-label={t.listLabel} className="px-page pt-2">
      <div className="rounded-control bg-muted/60 px-3">
        <button
          type="button"
          aria-expanded={open}
          aria-controls={listId}
          onClick={() => setOpen((o) => !o)}
          className="flex min-h-target w-full items-center justify-between gap-3 bg-transparent px-0 text-left text-secondary text-ink-2"
        >
          <span>{t.summary(lines.length)}</span>
          <span className="flex-none font-semibold text-ink">{open ? t.hide : t.show}</span>
        </button>
        {open && (
          <div id={listId} className="flex flex-col gap-2 border-t border-divider pt-1 pb-3">
            <ul className="m-0 flex list-none flex-col p-0">
              {lines.map((line) => (
                <li key={line.key}>
                  <GapRow line={line} onEditDay={onEditDay} onAddItem={onAddItem} />
                </li>
              ))}
            </ul>
            <p className="m-0 text-label text-ink-3">
              {t.aiHint}{' '}
              <Link to={routes.connectAi()} className="font-semibold">
                {t.connectAi}
              </Link>
            </p>
          </div>
        )}
      </div>
    </section>
  )
}
