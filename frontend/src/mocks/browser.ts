import { FetchInterceptor } from '@mswjs/interceptors/fetch'
import { XMLHttpRequestInterceptor } from '@mswjs/interceptors/XMLHttpRequest'
import { setupWorker } from 'msw/browser'
import { defineNetwork, InterceptorSource } from 'msw/experimental'
import { applyDevTripDay, TRIP_DAY_STORAGE_KEY } from './devClock'
import { handlers } from './handlers'
import { SCENARIO_STORAGE_KEY, setScenario, type Scenario } from './scenario'

/**
 * Started by main.tsx in `npm run dev` unless VITE_MOCK=off.
 * Uses the Service Worker when the browser allows it. Some embedded browsers
 * (in-app webviews, preview panes) refuse to register one; there we patch
 * `fetch` in the page instead so dev still works without a backend.
 */
export async function startMockWorker(): Promise<void> {
  // The home-screen app has its own storage and no console: VITE_MOCK_SCENARIO / VITE_MOCK_TRIP_DAY
  // on the dev server (e.g. `VITE_MOCK_SCENARIO=slow npm run dev`) win over what is stored.
  const saved = (import.meta.env.VITE_MOCK_SCENARIO ??
    window.localStorage.getItem(SCENARIO_STORAGE_KEY)) as Scenario | null
  if (saved) setScenario(saved)
  applyDevTripDay(import.meta.env.VITE_MOCK_TRIP_DAY ?? window.localStorage.getItem(TRIP_DAY_STORAGE_KEY))
  try {
    await setupWorker(...handlers).start({ onUnhandledFrame: 'bypass', quiet: true })
  } catch {
    const network = defineNetwork({
      sources: [new InterceptorSource({ interceptors: [new FetchInterceptor(), new XMLHttpRequestInterceptor()] })],
      handlers,
      onUnhandledFrame: 'bypass',
    })
    await network.enable()
    console.info('[mocks] Service Worker unavailable; mocking fetch in the page instead.')
  }
}
