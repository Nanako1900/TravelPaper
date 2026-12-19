import { useLayoutEffect, useRef, type KeyboardEvent } from 'react'
import { copy } from '@/copy'
import { cn } from '@/lib/cn'
import { formatDayLabel, weekdayShort } from '@/lib/time'

interface DateStripProps {
  dates: string[]
  selected: string
  onSelect: (date: string) => void
  /** Accessible name for the group. */
  label?: string
}

/** Scroll the strip just enough to show `button`, centring it when it was out of view. */
function keepInView(strip: HTMLElement, button: HTMLElement): void {
  const left = button.offsetLeft
  const right = left + button.offsetWidth
  const visible = left >= strip.scrollLeft && right <= strip.scrollLeft + strip.clientWidth
  if (visible) return
  strip.scrollLeft = Math.max(0, left - (strip.clientWidth - button.offsetWidth) / 2)
}

/**
 * A row of dates; the selected one is ink with white text (ui.md §6).
 * Toggle buttons with aria-pressed. Left/Right/Home/End move and select, and
 * only the selected date is in the tab order (roving tabindex).
 * Up to a week fills the width; a longer trip scrolls sideways and keeps the
 * selected day in view.
 */
export function DateStrip({ dates, selected, onSelect, label = copy.ui.dateStripLabel }: DateStripProps) {
  const stripRef = useRef<HTMLDivElement | null>(null)
  const refs = useRef<Array<HTMLButtonElement | null>>([])
  const selectedIndex = dates.indexOf(selected)

  useLayoutEffect(() => {
    const strip = stripRef.current
    const button = refs.current[selectedIndex]
    if (strip && button) keepInView(strip, button)
  }, [selectedIndex])

  const move = (index: number) => {
    const date = dates[index]
    if (date === undefined) return
    onSelect(date)
    refs.current[index]?.focus()
  }

  const onKeyDown = (e: KeyboardEvent<HTMLButtonElement>, i: number) => {
    const last = dates.length - 1
    const next = { ArrowRight: Math.min(i + 1, last), ArrowLeft: Math.max(i - 1, 0), Home: 0, End: last }[e.key]
    if (next === undefined) return
    e.preventDefault()
    move(next)
  }

  return (
    <div
      ref={stripRef}
      role="group"
      aria-label={label}
      className="relative -m-1 flex gap-1.5 overflow-x-auto overscroll-x-contain p-1 [scrollbar-width:thin]"
    >
      {dates.map((date, i) => {
        const on = date === selected
        const day = Number(date.slice(8, 10))
        return (
          <button
            key={date}
            ref={(el) => {
              refs.current[i] = el
            }}
            type="button"
            aria-pressed={on}
            aria-label={formatDayLabel(date)}
            tabIndex={on ? 0 : -1}
            onClick={() => onSelect(date)}
            onKeyDown={(e) => onKeyDown(e, i)}
            className={cn(
              'flex min-h-[60px] min-w-[48px] flex-1 basis-0 flex-col items-center justify-center gap-0.5 rounded-[12px] border p-0',
              on ? 'border-ink bg-ink text-white' : 'border-line-strong bg-surface text-ink',
            )}
          >
            <span aria-hidden="true" className="text-nav">
              {weekdayShort(date)}
            </span>
            <span aria-hidden="true" className="tabular text-section font-bold">
              {day}
            </span>
          </button>
        )
      })}
    </div>
  )
}
