import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { App } from './app/App'
import { confirmWhoIsLoggedIn, prepareLocalCache, resumeLastBook } from './app/launch'
import { createQueryClient } from './app/queryClient'
import { createAppRouter } from './app/router'
import './styles/index.css'

/**
 * In `npm run dev` the API is mocked with MSW (src/mocks) unless VITE_MOCK=off,
 * in which case requests go through the Vite proxy to the backend on :8080.
 * Production builds never include the mocks (`npm run build:mock` is the
 * exception: a separate build in dist-mock/, never deployed).
 */
async function enableMocks(): Promise<void> {
  // `npm run build:mock`: a production build with the mocks inside the page, to try the offline app.
  if (import.meta.env.MODE === 'mock') {
    const { startMockInPage } = await import('./mocks/browser')
    return startMockInPage()
  }
  if (!import.meta.env.DEV || import.meta.env.VITE_MOCK === 'off') return
  const { startMockWorker } = await import('./mocks/browser')
  await startMockWorker()
}

const root = document.getElementById('root')
if (!root) throw new Error('#root missing')

const client = createQueryClient()
// A new version of the app waiting to take over (README "Offline"); its own small chunk.
const boot = import('./app/sw/boot')
void Promise.all([
  enableMocks().catch((err: unknown) => console.error('[mocks] failed to start', err)),
  prepareLocalCache(client).catch(() => undefined),
  boot.then((m) => m.adoptWaitingShell()).catch(() => false),
]).then(([, , reloading]) => {
  if (reloading) return
  confirmWhoIsLoggedIn(client)
  resumeLastBook()
  createRoot(root).render(
    <StrictMode>
      <App client={client} router={createAppRouter()} />
    </StrictMode>,
  )
  void boot.then((m) => setTimeout(m.bootDone, 0)).catch(() => undefined)
})
