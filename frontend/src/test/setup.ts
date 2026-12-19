import '@testing-library/jest-dom/vitest'
import { cleanup } from '@testing-library/react'
import { afterAll, afterEach, beforeAll, beforeEach } from 'vitest'
import { setCsrfToken } from '@/api/client'
import { resetDb } from '@/mocks/db'
import { setScenario } from '@/mocks/scenario'
import { server } from '@/mocks/server'

// Every test talks to the same MSW handlers as `npm run dev`.
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }))
beforeEach(() => {
  resetDb()
  setScenario('default')
  setCsrfToken(null)
})
afterEach(() => {
  cleanup()
  server.resetHandlers()
})
afterAll(() => server.close())
