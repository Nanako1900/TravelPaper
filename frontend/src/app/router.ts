import { createBrowserRouter, type RouterSubscriber } from 'react-router'
import type { TransitionDriver } from './pageTransitions'
import { appRoutes } from './routes'

/**
 * The browser router. Every update it sends to React goes through the page
 * transition driver (pageTransitions.ts) once that has loaded — it is not
 * needed for the first screen, so it comes in its own chunk; until then pages
 * just switch. Create it after the launch path is settled (main.tsx).
 */
export function createAppRouter() {
  const router = createBrowserRouter(appRoutes)
  let drive: TransitionDriver | null = null
  const subscribe = router.subscribe.bind(router)
  router.subscribe = (fn: RouterSubscriber) =>
    subscribe((state, opts) => (drive ? drive(fn, state, opts) : fn(state, opts)))
  if (typeof (document as { startViewTransition?: unknown }).startViewTransition === 'function') {
    void import('./pageTransitions')
      .then((m) => {
        drive = m.createTransitionDriver(router)
      })
      .catch(() => undefined)
  }
  return router
}

export type AppRouter = ReturnType<typeof createAppRouter>
