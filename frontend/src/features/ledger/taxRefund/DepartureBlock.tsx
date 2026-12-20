import { lazy, Suspense } from 'react'
import type { DepartureBlockProps } from './DepartureBlockView'

// Shown only on the departure day and the day before: its own chunk, so the
// entry chunk (今天 is in it) stays under 500 kB. Asked for as soon as this
// module loads, so it is here before 今天 or 退税 draws and nothing pops in.
const load = () => import('./DepartureBlockView')
const early = load().catch(() => undefined)
const View = lazy(() => early.then((m) => m ?? load()).then((m) => ({ default: m.DepartureBlock })))

/** Pinned on the departure day and the day before: who brings what to customs, and how much it should bring back. */
export function DepartureBlock(props: DepartureBlockProps) {
  return (
    <Suspense fallback={null}>
      <View {...props} />
    </Suspense>
  )
}
