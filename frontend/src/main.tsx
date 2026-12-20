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
 * Production builds never include the mocks.
 */
async function enableMocks(): Promise<void> {
  if (!import.meta.env.DEV || import.meta.env.VITE_MOCK === 'off') return
  const { startMockWorker } = await import('./mocks/browser')
  await startMockWorker()
}

const root = document.getElementById('root')
if (!root) throw new Error('#root missing')

const client = createQueryClient()
void Promise.all([
  enableMocks().catch((err: unknown) => console.error('[mocks] failed to start', err)),
  prepareLocalCache(client).catch(() => undefined),
]).then(() => {
  confirmWhoIsLoggedIn(client)
  resumeLastBook()
  createRoot(root).render(
    <StrictMode>
      <App client={client} router={createAppRouter()} />
    </StrictMode>,
  )
})
