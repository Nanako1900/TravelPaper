import type { QueryClient } from '@tanstack/react-query'
import { RouterProvider } from 'react-router/dom'
import { AppProviders } from './AppProviders'
import type { AppRouter } from './router'

export function App({ client, router }: { client: QueryClient; router: AppRouter }) {
  return (
    <AppProviders client={client}>
      <RouterProvider router={router} />
    </AppProviders>
  )
}
