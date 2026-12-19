import { lazy, Suspense, type ComponentProps } from 'react'
import type { ExpenseSheet as Sheet } from './ExpenseSheet'

// The sheet and its form libraries load the first time someone opens it: the
// 记一笔 button sits on every book page during the trip, so a static import
// would put them in the entry chunk.
const ExpenseSheet = lazy(() => import('./ExpenseSheet').then((m) => ({ default: m.ExpenseSheet })))

export function LazyExpenseSheet(props: ComponentProps<typeof Sheet>) {
  return (
    <Suspense fallback={null}>
      <ExpenseSheet {...props} />
    </Suspense>
  )
}
