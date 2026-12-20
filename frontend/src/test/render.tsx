import { render, waitFor, type RenderResult } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ReactElement } from 'react'
import { createMemoryRouter } from 'react-router'
import { RouterProvider } from 'react-router/dom'
import { AppProviders } from '@/app/AppProviders'
import { createQueryClient } from '@/app/queryClient'
import { appRoutes } from '@/app/routes'

/** Render the whole app at `path`, with real routes, providers and MSW. */
export function renderApp(
  path: string,
): RenderResult & { user: ReturnType<typeof userEvent.setup>; router: ReturnType<typeof createMemoryRouter> } {
  const client = createQueryClient()
  // Like the app (app/queryClient): writes never wait for the network, they fail at once.
  client.setDefaultOptions({
    queries: { retry: false, staleTime: 30_000 },
    mutations: { retry: false, networkMode: 'always' },
  })
  const router = createMemoryRouter(appRoutes, { initialEntries: [path] })
  const user = userEvent.setup()
  const result = render(
    <AppProviders client={client}>
      <RouterProvider router={router} />
    </AppProviders>,
  )
  return { ...result, user, router }
}

/** Render a single component inside the providers (no router). */
export function renderWithProviders(ui: ReactElement): RenderResult & { user: ReturnType<typeof userEvent.setup> } {
  const client = createQueryClient()
  const user = userEvent.setup()
  return { ...render(<AppProviders client={client}>{ui}</AppProviders>), user }
}

/**
 * Wait until nothing on the page is loading any more. Pages draw their real
 * header at once and their content after it, so a heading alone does not
 * mean the page has its data.
 */
export async function waitForPage(): Promise<void> {
  await waitFor(() => {
    if (document.querySelector('[aria-busy="true"]')) throw new Error('still loading')
  })
}
