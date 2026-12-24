import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { copy } from '@/copy'
import { BusyDots } from './Button'
import { UndoToastContext, type UndoToastApi, type UndoToastOptions } from './undoToastContext'

export const UNDO_TOAST_DEFAULT_MS = 6000
/** The "正在撤回…" toast gives up after this if no result toast came. */
const UNDOING_MAX_MS = 20000

interface ToastState extends UndoToastOptions {
  key: number
}

/**
 * Holds at most one toast; a new one replaces the old. The live region is
 * always mounted so screen readers announce each message.
 */
export function UndoToastProvider({ children }: { children: ReactNode }) {
  const [toast, setToast] = useState<ToastState | null>(null)
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null)
  const counter = useRef(0)

  const clear = () => {
    if (timer.current) clearTimeout(timer.current)
    timer.current = null
  }

  const dismiss = useCallback(() => {
    clear()
    setToast(null)
  }, [])

  const arm = useCallback(
    (ms: number) => {
      clear()
      timer.current = setTimeout(dismiss, ms)
    },
    [dismiss],
  )

  const show = useCallback((options: UndoToastOptions) => {
    counter.current += 1
    setToast({ ...options, key: counter.current })
  }, [])

  useEffect(() => {
    if (toast) arm(toast.durationMs ?? UNDO_TOAST_DEFAULT_MS)
    return clear
  }, [toast, arm])

  const api = useMemo<UndoToastApi>(() => ({ show, dismiss }), [show, dismiss])
  const resume = () => toast && arm(toast.durationMs ?? UNDO_TOAST_DEFAULT_MS)

  return (
    <UndoToastContext.Provider value={api}>
      {children}
      <div className="pointer-events-none fixed inset-x-0 bottom-[calc(74px+max(10px,env(safe-area-inset-bottom))+var(--nav-status-h,0px)+var(--toast-lift,0px))] z-50 flex justify-center px-page print:hidden">
        <div role="status" aria-live="polite" className="w-full max-w-[440px]">
          {toast && (
            <div
              key={toast.key}
              onMouseEnter={clear}
              onMouseLeave={resume}
              onFocus={clear}
              onBlur={resume}
              className="pointer-events-auto flex min-h-target items-center justify-between gap-3 rounded-control bg-ink py-1 pl-4 pr-1 text-[14px] text-white motion-safe:animate-toast-in"
            >
              <span className="flex items-center gap-2">
                {toast.message}
                {toast.message === copy.ui.undoing && <BusyDots />}
              </span>
              {toast.onUndo && (
                <button
                  type="button"
                  onClick={() => {
                    const undo = toast.onUndo
                    // Stays up until the result toast replaces it: a slow undo must not look like nothing happened.
                    show({ message: copy.ui.undoing, durationMs: UNDOING_MAX_MS })
                    undo?.()
                  }}
                  className="min-h-target rounded-control px-3 font-semibold text-white underline-offset-2 hover:underline"
                >
                  {copy.common.undo}
                </button>
              )}
            </div>
          )}
        </div>
      </div>
    </UndoToastContext.Provider>
  )
}
