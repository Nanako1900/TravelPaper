import { SHELL_CACHE_PREFIX } from './routing'

/**
 * The page's side of the service worker (README "Offline"): register it,
 * notice a new version, switch to it when asked, and the kill switch.
 * Loaded lazily after the first screen (app/OfflineShell.tsx).
 */

const SCRIPT = '/sw.js'
/** Look for a new version at most this often while the app stays open. */
const CHECK_EVERY_MS = 30 * 60_000

type Listener = () => void

export interface ShellUpdates {
  /** A new version is installed and waiting (or another tab already switched): 「有新版本 · 刷新」. */
  ready(): boolean
  subscribe(fn: Listener): () => void
  /** Switch to the new version and reload. Only ever on a tap. */
  apply(): void
  stop(): void
}

/** Ours, not MSW's dev worker. */
export const isShellWorker = (w: ServiceWorker | null | undefined) => Boolean(w?.scriptURL.endsWith(SCRIPT))

/** Unregister the worker and delete its caches. The kept vouchers and the outbox are not touched. */
export async function removeShell(): Promise<void> {
  const regs = await navigator.serviceWorker.getRegistrations()
  await Promise.all(regs.filter((r) => isShellWorker(r.active ?? r.waiting ?? r.installing)).map((r) => r.unregister()))
  const names = await caches.keys()
  await Promise.all(names.filter((n) => n.startsWith(SHELL_CACHE_PREFIX)).map((n) => caches.delete(n)))
}

/**
 * Kill switch, server side: when the site no longer serves `/sw.js` (404),
 * every phone drops its worker and caches at the next launch with a network,
 * and from then on loads from the server as if there never was one.
 */
async function killedByServer(): Promise<boolean> {
  try {
    const res = await fetch(SCRIPT, { method: 'HEAD', cache: 'no-store' })
    return res.status === 404
  } catch {
    return false // no answer: decide another time
  }
}

export function registerShell(): ShellUpdates {
  const sw = navigator.serviceWorker
  const listeners = new Set<Listener>()
  let ready = false
  let reloading = false
  let reg: ServiceWorkerRegistration | null = null
  let lastCheck = 0
  const hadController = isShellWorker(sw.controller)
  const setReady = () => {
    if (ready) return
    ready = true
    listeners.forEach((l) => l())
  }
  const watch = (r: ServiceWorkerRegistration) => {
    if (r.waiting && hadController) setReady()
    r.addEventListener('updatefound', () => {
      const next = r.installing
      next?.addEventListener('statechange', () => {
        // Installed while an older version runs this page: waiting for 刷新 or the next cold start.
        if (next.state === 'installed' && sw.controller) setReady()
      })
    })
  }
  const check = async () => {
    if (!reg || Date.now() - lastCheck < CHECK_EVERY_MS) return
    lastCheck = Date.now()
    try {
      await reg.update()
    } catch {
      if (navigator.onLine && (await killedByServer())) await removeShell().catch(() => undefined)
    }
  }
  const onControllerChange = () => {
    if (reloading) return window.location.reload()
    // Another tab switched versions: this page's code is the old one now.
    if (hadController) setReady()
  }
  const onVisible = () => {
    if (document.visibilityState === 'visible') void check()
  }
  sw.addEventListener('controllerchange', onControllerChange)
  document.addEventListener('visibilitychange', onVisible)
  sw.register(SCRIPT, { scope: '/', updateViaCache: 'none' }).then(
    (r) => {
      reg = r
      watch(r)
      void check()
    },
    async () => {
      if (navigator.onLine && (await killedByServer())) await removeShell().catch(() => undefined)
    },
  )
  return {
    ready: () => ready,
    subscribe: (fn) => {
      listeners.add(fn)
      return () => listeners.delete(fn)
    },
    apply: () => {
      const waiting = reg?.waiting
      reloading = true
      if (waiting) waiting.postMessage('skip-waiting')
      else window.location.reload()
    },
    stop: () => {
      sw.removeEventListener('controllerchange', onControllerChange)
      document.removeEventListener('visibilitychange', onVisible)
    },
  }
}
