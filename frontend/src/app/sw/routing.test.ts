import { describe, expect, it } from 'vitest'
import { routeOf } from './routing'

const ORIGIN = 'https://tp.example'
const PRECACHED = new Set(['/index.html', '/assets/index-abc.js', '/manifest.json', '/icons/icon-192.png'])
const req = (path: string, mode = 'cors', method = 'GET') => ({ url: `${ORIGIN}${path}`, method, mode })

describe('what the service worker does with a request', () => {
  it.each([
    // The app's own files: from the cache.
    [req('/assets/index-abc.js', 'no-cors'), 'precache'],
    [req('/manifest.json'), 'precache'],
    [req('/icons/icon-192.png', 'no-cors'), 'precache'],
    // Pages of the app: the cached shell.
    [req('/', 'navigate'), 'shell'],
    [req('/b/book-1/ledger', 'navigate'), 'shell'],
    [req('/s/share-token', 'navigate'), 'shell'],
    [req('/join/abc?x=1', 'navigate'), 'shell'],
    // Never touched: data, login, OAuth, MCP, discovery — also as page loads.
    [req('/api/v1/me'), 'network'],
    [req('/api/v1/books/b/attachments/a/content'), 'network'],
    [req('/api/v1/public/books/token'), 'network'],
    [req('/auth/login?return_to=%2F', 'navigate'), 'network'],
    [req('/auth/logout', 'cors', 'POST'), 'network'],
    [req('/oauth/authorize', 'navigate'), 'network'],
    [req('/mcp'), 'network'],
    [req('/mcp', 'cors', 'POST'), 'network'],
    [req('/.well-known/oauth-authorization-server'), 'network'],
    [req('/api', 'navigate'), 'network'],
    // Never cached: the worker script, MSW, files of another build, other origins, writes.
    [req('/sw.js'), 'network'],
    [req('/mockServiceWorker.js'), 'network'],
    [req('/assets/index-old.js', 'no-cors'), 'network'],
    [req('/robots.txt', 'navigate'), 'network'],
    [{ url: 'https://cdn.example/x.js', method: 'GET', mode: 'no-cors' }, 'network'],
    [{ url: 'https://other.example/', method: 'GET', mode: 'navigate' }, 'network'],
    [req('/b/book-1', 'navigate', 'POST'), 'network'],
    [req('/assets/index-abc.js', 'cors', 'PUT'), 'network'],
    [{ url: 'not a url', method: 'GET', mode: 'navigate' }, 'network'],
  ])('%j → %s', (r, expected) => {
    expect(routeOf(r, ORIGIN, PRECACHED)).toBe(expected)
  })

  it('does not mistake look-alike paths for the API', () => {
    expect(routeOf(req('/apiary', 'navigate'), ORIGIN, PRECACHED)).toBe('shell')
    expect(routeOf(req('/mcpx', 'navigate'), ORIGIN, PRECACHED)).toBe('shell')
  })
})
