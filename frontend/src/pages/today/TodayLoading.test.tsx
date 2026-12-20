import { screen } from '@testing-library/react'
import { http } from 'msw'
import { describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { apiError } from '@/mocks/http'
import { server } from '@/mocks/server'
import { renderApp } from '@/test/render'

describe('今天 while loading', () => {
  it('draws once with its reminders, instead of letting them push the page later', async () => {
    renderApp(routes.today(SAMPLE.bookId))
    expect(screen.getByText('正在加载')).toBeInTheDocument()
    // The first time the page shows anything, 和你有关 is already there.
    const title = await screen.findByText('示例之旅')
    expect(title).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: '和你有关' })).toBeInTheDocument()
  })

  it('still draws when the reminders fail, and says so in their place (no loop back to the skeleton)', async () => {
    let calls = 0
    server.use(
      http.get('*/api/v1/me/attention', () => {
        calls += 1
        return apiError('internal')
      }),
    )
    renderApp(routes.today(SAMPLE.bookId))
    expect(await screen.findByText('提醒没能加载出来。')).toBeInTheDocument()
    await new Promise((r) => setTimeout(r, 200))
    expect(screen.queryByText('正在加载')).not.toBeInTheDocument()
    expect(calls).toBeLessThan(4)
  })
})
