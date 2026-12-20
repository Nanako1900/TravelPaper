import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { copy } from '@/copy'
import { cn } from '@/lib/cn'
import type { Inline } from './markdownParse'
import { columnMinWidths, FIT_COLUMNS } from './tableLayout'

interface Props {
  head: Inline[][]
  rows: Inline[][][]
  render: (xs: Inline[], key: string) => ReactNode[]
}

/** Whether there is more of the table to the right / left of what shows. */
function useOverflow() {
  const ref = useRef<HTMLDivElement>(null)
  const [edges, setEdges] = useState({ left: false, right: false })
  useEffect(() => {
    const el = ref.current
    if (!el) return
    const update = () => {
      const max = el.scrollWidth - el.clientWidth
      const next = { left: el.scrollLeft > 1, right: max - el.scrollLeft > 1 }
      setEdges((prev) => (prev.left === next.left && prev.right === next.right ? prev : next))
    }
    update()
    el.addEventListener('scroll', update, { passive: true })
    const ro = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(update)
    ro?.observe(el)
    return () => {
      el.removeEventListener('scroll', update)
      ro?.disconnect()
    }
  }, [])
  return { ref, edges }
}

/**
 * A Markdown table that keeps its columns readable on a phone: each column has
 * a floor (tableLayout.ts); a wide table scrolls sideways with its first column
 * pinned and the right edge fading while there is more. A table of up to three
 * columns always fits. On paper it is laid out at full width, never cut.
 *
 * The pinned column and the fade paint `--tp-md-bg` (the page ground unless the
 * surrounding card sets it).
 */
export function MarkdownTable({ head, rows, render }: Props) {
  const floors = useMemo(() => columnMinWidths(head, rows), [head, rows])
  const wide = head.length > FIT_COLUMNS
  const { ref, edges } = useOverflow()
  const pin = (c: number) =>
    wide && c === 0 && 'sticky left-0 z-[1] bg-[var(--tp-md-bg,var(--color-ground))] print:static print:bg-transparent'
  const cellBox = (c: number, children: ReactNode) => (
    <div className="tp-md-cell" style={{ minWidth: `${floors[c] ?? 3}em` }}>
      {children}
    </div>
  )
  return (
    <div className="tp-md-table">
      <div className="relative">
        <div
          ref={ref}
          className="overflow-x-auto overscroll-x-contain [-webkit-overflow-scrolling:touch] print:overflow-visible"
        >
          <table className="w-full border-collapse text-[14px] leading-6">
            <thead>
              <tr>
                {head.map((c, i) => (
                  <th
                    key={i}
                    scope="col"
                    className={cn(
                      'border-b border-line-strong px-2 py-1 text-left align-bottom font-semibold',
                      pin(i),
                      pin(i) && edges.left && 'shadow-[1px_0_0_var(--color-line-strong)]',
                    )}
                  >
                    {cellBox(i, render(c, `h${i}.`))}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((row, r) => (
                <tr key={r}>
                  {row.map((c, i) => (
                    <td
                      key={i}
                      className={cn(
                        'border-b border-divider px-2 py-1 align-top',
                        pin(i),
                        pin(i) && edges.left && 'shadow-[1px_0_0_var(--color-line)]',
                      )}
                    >
                      {cellBox(i, render(c, `${r}.${i}.`))}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {edges.right && (
          <div
            aria-hidden="true"
            className="pointer-events-none absolute inset-y-0 right-0 w-10 bg-linear-to-l from-[var(--tp-md-bg,var(--color-ground))] to-transparent print:hidden"
          />
        )}
      </div>
      {(edges.right || edges.left) && (
        <p className="m-0 mt-1 text-label text-ink-3 print:hidden">{copy.book.reader.tableScroll}</p>
      )}
    </div>
  )
}
