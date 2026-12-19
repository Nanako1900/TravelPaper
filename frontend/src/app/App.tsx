import { useState } from 'react'
import { createBrowserRouter } from 'react-router'
import { RouterProvider } from 'react-router/dom'
import { AppProviders } from './AppProviders'
import { createQueryClient } from './queryClient'
import { appRoutes } from './routes'

const router = createBrowserRouter(appRoutes)

export function App() {
  const [client] = useState(createQueryClient)
  return (
    <AppProviders client={client}>
      <RouterProvider router={router} />
    </AppProviders>
  )
}
