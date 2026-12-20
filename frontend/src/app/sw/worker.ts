/**
 * The app's service worker, built on its own into `dist/sw.js` (an IIFE, no
 * imports at run time) by the `offlineShell` plugin in vite.config.ts.
 * README "Offline" explains the design; the routing rules are in routing.ts.
 *
 * - install: download this build's files (`__PRECACHE__`) into `tp-shell-<version>`;
 *   any failure fails the install and the old worker stays.
 * - waiting: the page shows 「有新版本 · 刷新」 and sends `skip-waiting` on a tap,
 *   or at the next cold start before anything is drawn (app/sw/boot.ts).
 * - activate: delete every other `tp-shell-*` cache, take over open pages.
 * - fetch: see routing.ts. The API, login, OAuth, MCP and non-GET requests never reach a cache.
 *
 * Kill switch: built with `VITE_SW=off`, the same file unregisters itself and
 * deletes the shell caches (and never answers a request).
 */
import { routeOf, SHELL_CACHE_PREFIX, SHELL_URL } from './routing'

declare const __PRECACHE__: string[]
declare const __SHELL_VERSION__: string
declare const __SW_KILL__: boolean

// The DOM lib has no worker types; just what is used here.
interface ExtendableEvent extends Event {
  waitUntil(p: Promise<unknown>): void
}
interface FetchEvent extends ExtendableEvent {
  request: Request
  respondWith(r: Promise<Response>): void
}
interface WorkerScope {
  location: Location
  registration: ServiceWorkerRegistration
  clients: { claim(): Promise<void> }
  skipWaiting(): Promise<void>
  addEventListener(type: 'install' | 'activate', fn: (e: ExtendableEvent) => void): void
  addEventListener(type: 'fetch', fn: (e: FetchEvent) => void): void
  addEventListener(type: 'message', fn: (e: MessageEvent) => void): void
}

const sw = self as unknown as WorkerScope
const CACHE = `${SHELL_CACHE_PREFIX}${__SHELL_VERSION__}`
const PRECACHED = new Set(__PRECACHE__)

async function deleteShellCaches(keep: string | null): Promise<void> {
  const names = await caches.keys()
  await Promise.all(names.filter((n) => n.startsWith(SHELL_CACHE_PREFIX) && n !== keep).map((n) => caches.delete(n)))
}

/** A redirected response cannot answer a navigation in Safari: keep a clean copy. */
async function storable(res: Response): Promise<Response> {
  if (!res.redirected) return res
  return new Response(await res.blob(), { status: res.status, statusText: res.statusText, headers: res.headers })
}

async function install(): Promise<void> {
  const cache = await caches.open(CACHE)
  try {
    await Promise.all(
      [...PRECACHED].map(async (path) => {
        // `reload`: past the HTTP cache, so a half-updated proxy or browser cache cannot mix builds.
        const res = await fetch(new Request(path, { cache: 'reload', credentials: 'same-origin' }))
        if (!res.ok) throw new Error(`precache ${path}: ${res.status}`)
        await cache.put(path, await storable(res))
      }),
    )
  } catch (err) {
    await caches.delete(CACHE)
    throw err
  }
  // The very first worker has nothing to replace: it takes over at once.
  if (!sw.registration.active) await sw.skipWaiting()
}

async function answer(req: Request, route: 'precache' | 'shell'): Promise<Response> {
  const cache = await caches.open(CACHE)
  const hit = await cache.match(route === 'shell' ? SHELL_URL : new URL(req.url).pathname)
  return hit ?? fetch(req)
}

if (__SW_KILL__) {
  sw.addEventListener('install', (e) => e.waitUntil(sw.skipWaiting()))
  sw.addEventListener('activate', (e) =>
    e.waitUntil(deleteShellCaches(null).then(() => sw.registration.unregister().then(() => undefined))),
  )
} else {
  sw.addEventListener('install', (e) => e.waitUntil(install()))
  sw.addEventListener('activate', (e) => e.waitUntil(deleteShellCaches(CACHE).then(() => sw.clients.claim())))
  sw.addEventListener('message', (e) => {
    if (e.data === 'skip-waiting') void sw.skipWaiting()
  })
  sw.addEventListener('fetch', (e) => {
    const route = routeOf(e.request, sw.location.origin, PRECACHED)
    if (route !== 'network') e.respondWith(answer(e.request, route))
  })
}
