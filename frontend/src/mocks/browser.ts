import { FetchInterceptor } from '@mswjs/interceptors/fetch'
import { XMLHttpRequestInterceptor } from '@mswjs/interceptors/XMLHttpRequest'
import { http, HttpResponse, type RequestHandler } from 'msw'
import { setupWorker } from 'msw/browser'
import { defineNetwork, InterceptorSource } from 'msw/experimental'
import { applyDevTripDay, TRIP_DAY_STORAGE_KEY } from './devClock'
import { applyDevCover, COVER_STORAGE_KEY } from './devCover'
import { seedDepartures } from './fixtures/departures'
import { seedPayee } from './fixtures/payee'
import { handlers } from './handlers'
import { SCENARIO_STORAGE_KEY, setScenario, type Scenario } from './scenario'

/**
 * Started by main.tsx in `npm run dev` unless VITE_MOCK=off.
 * Uses the Service Worker when the browser allows it. Some embedded browsers
 * (in-app webviews, preview panes) refuse to register one; there we patch
 * `fetch` in the page instead so dev still works without a backend.
 */
function applyStoredSettings(): void {
  // The home-screen app has its own storage and no console: VITE_MOCK_SCENARIO / VITE_MOCK_TRIP_DAY / VITE_MOCK_COVER
  // on the dev server (e.g. `VITE_MOCK_SCENARIO=slow npm run dev`) win over what is stored.
  const saved = (import.meta.env.VITE_MOCK_SCENARIO ??
    window.localStorage.getItem(SCENARIO_STORAGE_KEY)) as Scenario | null
  if (saved) setScenario(saved)
  if (saved === 'departures') seedDepartures()
  if (saved === 'payee') seedPayee()
  applyDevTripDay(import.meta.env.VITE_MOCK_TRIP_DAY ?? window.localStorage.getItem(TRIP_DAY_STORAGE_KEY))
  applyDevCover(import.meta.env.VITE_MOCK_COVER ?? window.localStorage.getItem(COVER_STORAGE_KEY))
}

async function inPage(list: RequestHandler[]): Promise<void> {
  const network = defineNetwork({
    sources: [new InterceptorSource({ interceptors: [new FetchInterceptor(), new XMLHttpRequestInterceptor()] })],
    handlers: list,
    onUnhandledFrame: 'bypass',
  })
  await network.enable()
}

export async function startMockWorker(): Promise<void> {
  applyStoredSettings()
  try {
    await setupWorker(...handlers).start({ onUnhandledFrame: 'bypass', quiet: true })
  } catch {
    await inPage(handlers)
    console.info('[mocks] Service Worker unavailable; mocking fetch in the page instead.')
  }
}

/** Every mocked API request, for checking the offline app by hand or from a script (README "Offline"). */
export interface MockRequestLog {
  method: string
  path: string
  idempotencyKey: string | null
  offline: boolean
}

/**
 * `npm run build:mock`: the mocks inside the page (never as a service
 * worker: the app's own worker has the scope). The page cannot really lose
 * the network when the mock answers in the page, so a request made while the
 * browser says it is offline fails like a lost connection. Each request is
 * logged on `window.__tpMockLog`. The data lives in memory: a reload starts
 * from the 示例之旅 again.
 */
export async function startMockInPage(): Promise<void> {
  applyStoredSettings()
  const log: MockRequestLog[] = []
  ;(window as Window & { __tpMockLog?: MockRequestLog[] }).__tpMockLog = log
  const gate = http.all(/\/(api|auth)\//, ({ request }) => {
    const offline = navigator.onLine === false
    log.push({
      method: request.method,
      path: new URL(request.url).pathname,
      idempotencyKey: request.headers.get('Idempotency-Key'),
      offline,
    })
    if (offline) return HttpResponse.error()
    return undefined
  })
  await inPage([gate, ...handlers])
}
