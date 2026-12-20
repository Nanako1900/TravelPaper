import { act, render, screen } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '@/api/errors'
import { routes } from '@/app/paths'
import { LoadingRegion, Skeleton } from '@/components/ui'
import { errorText } from '@/lib/errors'
import { noteNetwork } from '@/lib/network'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { api } from '@/mocks/http'
import { server } from '@/mocks/server'
import { createMemoryRouter } from 'react-router'
import { RouterProvider } from 'react-router/dom'
import { AppProviders } from '../AppProviders'
import { createQueryClient, retryDelay, shouldRetry } from '../queryClient'
import { appRoutes } from '../routes'

afterEach(() => {
  act(() => {
    noteNetwork(false)
    window.dispatchEvent(new Event('online'))
  })
})

const NOT_SAVED = '这一页还没存到手机里，连上网络后会自动加载。'

describe('pages never loaded on this phone, without a network', () => {
  it('a skeleton turns into a plain sentence after a moment, not a pulse forever', async () => {
    vi.spyOn(navigator, 'onLine', 'get').mockReturnValue(false)
    render(
      <LoadingRegion>
        <Skeleton className="h-8" />
      </LoadingRegion>,
    )
    expect(screen.queryByText(NOT_SAVED)).not.toBeInTheDocument()
    expect(await screen.findByText(NOT_SAVED)).toBeInTheDocument()
  })

  it('also when the browser says online but requests get no answer (a subway, hotel Wi-Fi)', async () => {
    server.use(http.get(api('/books/:bookId/history'), () => HttpResponse.error()))
    server.use(http.get(api('/books/:bookId/snapshots'), () => HttpResponse.error()))
    // The app's own retry rules (renderApp turns retries off): no answer is tried again, never an error page.
    const router = createMemoryRouter(appRoutes, { initialEntries: [routes.history(SAMPLE.bookId)] })
    render(
      <AppProviders client={createQueryClient()}>
        <RouterProvider router={router} />
      </AppProviders>,
    )
    expect(await screen.findByText(NOT_SAVED, {}, { timeout: 3000 })).toBeInTheDocument()
    expect(screen.queryByText('没能加载出来。')).not.toBeInTheDocument()
  })

  it('a skeleton stays a skeleton while the network is there', async () => {
    render(
      <LoadingRegion>
        <Skeleton className="h-8" />
      </LoadingRegion>,
    )
    await new Promise((r) => setTimeout(r, 500))
    expect(screen.queryByText(NOT_SAVED)).not.toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveAttribute('aria-busy', 'true')
  })
})

describe('how reads and writes treat a missing network', () => {
  it('reads keep trying when there is no answer (the copy on the phone stays on screen), not after a refusal', () => {
    const network = new ApiError(0, 'network', 'x')
    expect(shouldRetry(10, network)).toBe(true)
    expect(shouldRetry(0, new ApiError(404, 'not_found', 'x'))).toBe(false)
    expect(shouldRetry(0, new ApiError(503, 'unavailable', 'x'))).toBe(true)
    expect(shouldRetry(1, new ApiError(503, 'unavailable', 'x'))).toBe(false)
    expect([0, 1, 4, 10].map(retryDelay)).toEqual([1000, 2000, 16000, 30000])
  })

  it('a write without a network says that this step needs one', () => {
    const err = new ApiError(0, 'network', 'x')
    expect(errorText(err)).toBe('连不上服务器，看看网络再试。')
    vi.spyOn(navigator, 'onLine', 'get').mockReturnValue(false)
    expect(errorText(err)).toBe('没有网络，这一步需要联网。')
  })
})
