/**
 * What the service worker does with a request (README "Offline"). Pure, so the
 * rules are tested without a worker: everything the worker answers itself is
 * decided here, and anything not named is left to the network untouched.
 */

/** Every cache the worker owns starts with this; other caches (the voucher store) are never touched by it. */
export const SHELL_CACHE_PREFIX = 'tp-shell-'

/** The app's one HTML page, served for every in-app address. */
export const SHELL_URL = '/index.html'

/**
 * Never answered by the worker, whatever the method: the API (the query cache
 * keeps data, app/localCache), login and OAuth (they must reach the server and
 * set cookies), the MCP endpoint and discovery documents.
 */
const NEVER_TOUCHED = ['/api', '/auth', '/oauth', '/mcp', '/.well-known']

/** The worker script itself and MSW's dev worker are never served from a cache. */
const NEVER_CACHED_FILES = new Set(['/sw.js', '/mockServiceWorker.js'])

/**
 * `network`: the worker does not call `respondWith` at all (the browser goes to the network as if there were no worker);
 * `precache`: a file of this build, from the worker's cache (the network if it is missing);
 * `shell`: an in-app address opened as a page: the cached index.html.
 */
export type SwRoute = 'network' | 'precache' | 'shell'

export interface RequestFacts {
  url: string
  method: string
  /** `navigate` for a page load. */
  mode: string
}

export function isNeverTouched(pathname: string): boolean {
  return NEVER_TOUCHED.some((p) => pathname === p || pathname.startsWith(`${p}/`))
}

/** The last path segment has a dot: a file, not an in-app address. */
const looksLikeFile = (pathname: string) => /\.[^/]*$/.test(pathname)

export function routeOf(req: RequestFacts, origin: string, precached: ReadonlySet<string>): SwRoute {
  if (req.method !== 'GET') return 'network'
  let url: URL
  try {
    url = new URL(req.url)
  } catch {
    return 'network'
  }
  if (url.origin !== origin) return 'network'
  const path = url.pathname
  if (isNeverTouched(path) || NEVER_CACHED_FILES.has(path)) return 'network'
  if (precached.has(path)) return 'precache'
  if (req.mode === 'navigate' && !looksLikeFile(path)) return 'shell'
  return 'network'
}
