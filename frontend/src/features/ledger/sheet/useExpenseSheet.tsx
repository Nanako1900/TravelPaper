import { useState } from 'react'
import type { Book, Member } from '@/api/types'
import { useExpenseActions } from '../useExpenseActions'
import type { SheetTarget } from './ExpenseSheet'
import { holdKeyboard } from './keyboard'
import { LazyExpenseSheet } from './LazyExpenseSheet'

let opened = 0

/**
 * The 记一笔 sheet for any page: `open({ kind: 'create', prefill })` or
 * `open({ kind: 'edit', expense })`, and render `element`. The write actions
 * live here, in the host page, so the undo toast keeps working after the
 * sheet closes.
 */
export function useExpenseSheet(book: Book | undefined, members: Member[]) {
  const actions = useExpenseActions(book?.id ?? '')
  const [state, setState] = useState<{ target: SheetTarget; key: number } | null>(null)
  const open = (target: SheetTarget) => {
    // Inside the tap: lets iOS raise the keyboard for the amount once the sheet is in.
    if (target.kind === 'create' && !book?.archived) holdKeyboard()
    actions.reset()
    opened += 1
    setState({ target, key: opened })
  }
  const close = () => {
    actions.reset()
    setState(null)
  }
  const element =
    state && book ? (
      <LazyExpenseSheet
        key={state.key}
        book={book}
        members={members}
        target={state.target}
        actions={actions}
        onClose={close}
      />
    ) : null
  return { open, close, element, isOpen: state !== null, actions }
}
