import { useEffect, useId, useRef, useState, type CSSProperties, type ReactNode, type RefObject } from 'react'
import { createPortal } from 'react-dom'
import { copy } from '@/copy'
import { cn } from '@/lib/cn'
import { CloseIcon } from './icons'

interface BottomSheetProps {
  open: boolean
  onClose: () => void
  title: ReactNode
  children: ReactNode
  /** Sticky footer, usually the single primary action. Stays just above the keyboard. */
  footer?: ReactNode
  /** What takes focus when the sheet opens; the first focusable element (the close button) by default. */
  initialFocus?: RefObject<HTMLElement | null>
}

const FOCUSABLE =
  'a[href],button:not([disabled]),input:not([disabled]),select:not([disabled]),textarea:not([disabled]),[tabindex]:not([tabindex="-1"])'

/** The part of the layout the person can see: smaller than the window while the on-screen keyboard is up. */
interface VisibleArea {
  top: number
  height: number
  keyboard: boolean
}

/**
 * iOS Safari does not shrink the layout for the keyboard (nor do `vh`/`dvh`
 * follow it): it slides the visual viewport instead. Track it, so the sheet
 * can sit inside what is actually visible, with its footer right above the keys.
 */
function useVisibleArea(open: boolean): VisibleArea | null {
  const [area, setArea] = useState<VisibleArea | null>(null)
  useEffect(() => {
    const vv = typeof window === 'undefined' ? undefined : window.visualViewport
    if (!open || !vv) return
    const update = () =>
      setArea({ top: vv.offsetTop, height: vv.height, keyboard: window.innerHeight - vv.height > 120 })
    update()
    vv.addEventListener('resize', update)
    vv.addEventListener('scroll', update)
    return () => {
      vv.removeEventListener('resize', update)
      vv.removeEventListener('scroll', update)
      setArea(null)
    }
  }, [open])
  return area
}

/** Scroll the focused field into the visible part of the sheet's body, without moving the page behind. */
function revealFocused(body: HTMLElement | null) {
  const el = document.activeElement
  if (!body || !(el instanceof HTMLElement) || !body.contains(el)) return
  const box = body.getBoundingClientRect()
  const r = el.getBoundingClientRect()
  const margin = 12
  if (r.bottom > box.bottom - margin) body.scrollTop += r.bottom - box.bottom + margin
  else if (r.top < box.top + margin) body.scrollTop -= box.top + margin - r.top
}

/** Lock the page behind (overflow on both html and body: iOS needs the root too). */
function lockPage(): () => void {
  const root = document.documentElement
  const prev = [root.style.overflow, document.body.style.overflow]
  root.style.overflow = 'hidden'
  document.body.style.overflow = 'hidden'
  return () => {
    root.style.overflow = prev[0] ?? ''
    document.body.style.overflow = prev[1] ?? ''
  }
}

/**
 * Edit panel that slides up from the bottom (ui.md §6). Modal: focus moves in,
 * Tab is trapped, Escape and the backdrop close it, focus returns to the
 * opener. Callers close it after a successful save.
 *
 * On a phone it stays inside the visible area: at most 88% of the dynamic
 * viewport, shrinking to what is left above the keyboard, footer last and
 * always in view, the focused field scrolled into view, and scrolling inside
 * it never moves the page behind.
 */
export function BottomSheet({ open, onClose, title, children, footer, initialFocus }: BottomSheetProps) {
  const titleId = useId()
  const panelRef = useRef<HTMLDivElement>(null)
  const bodyRef = useRef<HTMLDivElement>(null)
  const onCloseRef = useRef(onClose)
  const area = useVisibleArea(open)
  useEffect(() => {
    onCloseRef.current = onClose
  })

  useEffect(() => {
    if (!open) return
    const opener = document.activeElement as HTMLElement | null
    const panel = panelRef.current
    const first = panel?.querySelector<HTMLElement>(FOCUSABLE)
    ;(initialFocus?.current ?? first ?? panel)?.focus()
    const unlock = lockPage()

    const onKey = (e: globalThis.KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault()
        onCloseRef.current()
        return
      }
      if (e.key !== 'Tab' || !panel) return
      const items = Array.from(panel.querySelectorAll<HTMLElement>(FOCUSABLE))
      if (items.length === 0) return
      const firstEl = items[0]
      const lastEl = items[items.length - 1]
      if (e.shiftKey && document.activeElement === firstEl) {
        e.preventDefault()
        lastEl?.focus()
      } else if (!e.shiftKey && document.activeElement === lastEl) {
        e.preventDefault()
        firstEl?.focus()
      }
    }
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('keydown', onKey)
      unlock()
      opener?.focus()
    }
    // initialFocus is read once, when the sheet opens.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open])

  // When the keyboard comes up (or the focus moves), keep the focused field in view.
  useEffect(() => {
    if (!open) return
    const id = requestAnimationFrame(() => revealFocused(bodyRef.current))
    return () => cancelAnimationFrame(id)
  }, [open, area?.height])

  if (!open) return null

  return createPortal(
    <div
      className="fixed inset-x-0 top-0 z-40 flex h-dvh items-end justify-center"
      style={area ? { top: area.top, height: area.height } : undefined}
      data-keyboard={area?.keyboard ? 'true' : undefined}
    >
      <div
        aria-hidden="true"
        data-testid="sheet-backdrop"
        // Fixed, not absolute: it also dims what shows through the keyboard's
        // translucent bar, below the visible area the sheet sits in.
        className="fixed inset-0 touch-none bg-ink/40"
        onClick={onClose}
      />
      <div
        ref={panelRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        tabIndex={-1}
        className="relative flex max-h-[min(88dvh,calc(100%-8px))] w-full max-w-content flex-col rounded-t-card bg-surface motion-safe:animate-sheet-in"
      >
        <div className="flex flex-none items-center justify-between gap-3 border-b border-divider py-1 pl-page pr-2">
          <h2 id={titleId} className="m-0 text-section font-bold">
            {title}
          </h2>
          <button
            type="button"
            onClick={onClose}
            aria-label={copy.ui.sheetClose}
            className="flex h-target w-target items-center justify-center rounded-control text-ink-2"
          >
            <CloseIcon />
          </button>
        </div>
        <div
          ref={bodyRef}
          onFocus={() => requestAnimationFrame(() => revealFocused(bodyRef.current))}
          // With no footer the body is the last thing: keep it clear of the home indicator.
          // A sticky footer inside the body reads --sheet-pad-b to reach the sheet's bottom edge.
          style={
            {
              '--sheet-pad-b': footer || area?.keyboard ? '16px' : 'max(16px, env(safe-area-inset-bottom))',
            } as CSSProperties
          }
          className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-page pt-4 pb-[var(--sheet-pad-b)]"
        >
          {children}
        </div>
        {footer && (
          <div
            className={cn(
              'flex-none border-t border-divider px-page pt-3',
              // Above the keyboard the home indicator is hidden: no need for its inset there.
              area?.keyboard ? 'pb-3' : 'pb-[max(12px,env(safe-area-inset-bottom))]',
            )}
          >
            {footer}
          </div>
        )}
      </div>
    </div>,
    document.body,
  )
}
