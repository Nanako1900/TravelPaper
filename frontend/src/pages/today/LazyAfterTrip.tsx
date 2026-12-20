import { lazy, Suspense, type ComponentProps } from 'react'
import type { AfterTrip as View } from './AfterTrip'

// 回来后 only: its own chunk, so the entry chunk (今天 is in it) stays under
// 500 kB. Asked for as soon as this module loads, so it is here before 今天
// draws and nothing pops in (the service worker keeps it for offline starts).
const load = () => import('./AfterTrip')
const early = load().catch(() => undefined)
const AfterTripView = lazy(() => early.then((m) => m ?? load()).then((m) => ({ default: m.AfterTrip })))

export function AfterTrip(props: ComponentProps<typeof View>) {
  return (
    <Suspense fallback={null}>
      <AfterTripView {...props} />
    </Suspense>
  )
}
