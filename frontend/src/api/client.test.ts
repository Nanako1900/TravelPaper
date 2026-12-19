import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { server } from '@/mocks/server'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { request, setCsrfToken } from './client'
import { ApiError } from './errors'

const url = (p: string) => `*/api/v1${p}`

describe('request', () => {
  it('fetches the CSRF token from /me before the first write and sends it', async () => {
    let seen: string | null = null
    server.use(
      http.post(url('/ping'), ({ request: r }) => {
        seen = r.headers.get('X-TP-CSRF')
        return HttpResponse.json({ ok: true })
      }),
    )
    await request('/ping', { method: 'POST', body: {} })
    expect(seen).toBe(SAMPLE.csrfToken)
  })

  it('does not send CSRF on GET', async () => {
    setCsrfToken('t')
    let seen: string | null = 'unset'
    server.use(
      http.get(url('/ping'), ({ request: r }) => {
        seen = r.headers.get('X-TP-CSRF')
        return HttpResponse.json({})
      }),
    )
    await request('/ping')
    expect(seen).toBeNull()
  })

  it('sends If-Match and refuses PATCH/DELETE without it', async () => {
    setCsrfToken('t')
    let seen: string | null = null
    server.use(
      http.patch(url('/thing'), ({ request: r }) => {
        seen = r.headers.get('If-Match')
        return HttpResponse.json({})
      }),
    )
    await request('/thing', { method: 'PATCH', body: {}, ifMatch: 7 })
    expect(seen).toBe('"7"')
    await expect(request('/thing', { method: 'DELETE' })).rejects.toThrow(/ifMatch/)
  })

  it('returns X-Change-Set from write responses and forwards it on request', async () => {
    setCsrfToken('t')
    let forwarded: string | null = null
    server.use(
      http.post(url('/thing'), ({ request: r }) => {
        forwarded = r.headers.get('X-Change-Set')
        return HttpResponse.json({ id: 1 }, { headers: { 'X-Change-Set': 'cs-9' } })
      }),
    )
    const res = await request<{ id: number }>('/thing', { method: 'POST', body: {}, changeSet: 'cs-1' })
    expect(res.changeSetId).toBe('cs-9')
    expect(res.data.id).toBe(1)
    expect(forwarded).toBe('cs-1')
  })

  it('parses the error envelope into a typed ApiError', async () => {
    server.use(
      http.get(url('/thing'), () =>
        HttpResponse.json(
          { error: { code: 'version_conflict', message: 'version conflict', details: { current: { version: 3 } } } },
          { status: 409 },
        ),
      ),
    )
    const err = await request('/thing').catch((e: unknown) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect(err).toMatchObject({ status: 409, code: 'version_conflict', details: { current: { version: 3 } } })
  })

  it('maps unknown codes, non-JSON bodies and network failures', async () => {
    server.use(
      http.get(url('/weird'), () => HttpResponse.json({ error: { code: 'brand_new', message: 'x' } }, { status: 418 })),
      http.get(url('/html'), () => new HttpResponse('<html>bad gateway</html>', { status: 502 })),
      http.get(url('/down'), () => HttpResponse.error()),
    )
    await expect(request('/weird')).rejects.toMatchObject({ code: 'unknown', status: 418 })
    await expect(request('/html')).rejects.toMatchObject({ code: 'unknown', status: 502 })
    await expect(request('/down')).rejects.toMatchObject({ code: 'network', status: 0 })
  })
})
