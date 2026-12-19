import { createContext, useContext } from 'react'

export interface UndoToastOptions {
  /** e.g. "已保存", "已认领". The toast appends "· 撤回" when `onUndo` is given. */
  message: string
  onUndo?: () => void
  /** Default 6000 ms. The timer pauses while the toast has focus or hover. */
  durationMs?: number
}

export interface UndoToastApi {
  show: (options: UndoToastOptions) => void
  dismiss: () => void
}

export const UndoToastContext = createContext<UndoToastApi | null>(null)

/** Show "已保存 · 撤回" after a save or delete (ui.md §6 撤回提示). */
export function useUndoToast(): UndoToastApi {
  const ctx = useContext(UndoToastContext)
  if (!ctx) throw new Error('useUndoToast must be used inside <UndoToastProvider>')
  return ctx
}
