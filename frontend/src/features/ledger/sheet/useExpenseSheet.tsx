import { lazy, Suspense, useState } from 'react'
import type { Book, Member } from '@/api/types'
import { useExpenseActions } from '../useExpenseActions'
import type { SheetTarget } from './ExpenseSheet'

// The sheet and its form libraries load the first time someone opens it: the
// 记一笔 button sits on every book page during the trip, so a static import
// would put them in the entry chunk.
const ExpenseSheet = lazy(() => import('./ExpenseSheet').then((m) => ({ default: m.ExpenseSheet })))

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
      <Suspense fallback={null}>
        <ExpenseSheet
          key={state.key}
          book={book}
          members={members}
          target={state.target}
          actions={actions}
          onClose={close}
        />
      </Suspense>
    ) : null
  return { open, close, element, isOpen: state !== null, actions }
}
