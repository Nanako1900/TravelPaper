import { QueryClientProvider, type QueryClient } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { UndoToastProvider } from '@/components/ui'

/** Everything a page needs around it. Tests use the same providers (src/test/render.tsx). */
export function AppProviders({ client, children }: { client: QueryClient; children: ReactNode }) {
  return (
    <QueryClientProvider client={client}>
      <UndoToastProvider>{children}</UndoToastProvider>
    </QueryClientProvider>
  )
}
