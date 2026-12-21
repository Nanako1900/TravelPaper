import '@testing-library/jest-dom/vitest'
import { cleanup, configure } from '@testing-library/react'
import { afterAll, afterEach, beforeAll, beforeEach } from 'vitest'
import { setCsrfToken } from '@/api/client'
import { setNow } from '@/lib/clock'
import { resetDb } from '@/mocks/db'
import { setScenario } from '@/mocks/scenario'
import { server } from '@/mocks/server'
import { installViewport, resetViewport } from './viewport'

// jsdom has no layout: scrolling is a no-op here (and it logs "Not implemented"
// for window.scrollTo, which React Router's ScrollRestoration calls).
window.scrollTo = () => undefined

// A lazy page plus its first query can take over the default 1 s on a loaded CI
// runner. This only lengthens how long `findBy*` and `waitFor` keep trying.
configure({ asyncUtilTimeout: 3000 })

// Every test starts on a phone (390px); `setViewport` from ./viewport switches.
installViewport()

// Every test talks to the same MSW handlers as `npm run dev`.
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }))
beforeEach(() => {
  window.localStorage.clear()
  resetDb()
  setScenario('default')
  setCsrfToken(null)
  resetViewport()
})
afterEach(() => {
  cleanup()
  setNow(null)
  server.resetHandlers()
})
afterAll(() => server.close())
