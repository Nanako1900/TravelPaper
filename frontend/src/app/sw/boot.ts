/**
 * Before the first draw (main.tsx; in the entry chunk, so kept tiny). README "Offline".
 *
 * A new version that finished installing while the app was last open takes
 * over at a cold start — the only moment nobody is typing or has a sheet
 * open — at the cost of one reload. Not when offline: then the version that
 * is running stays until a start with a network.
 */
const SWITCHED = 'tp:sw-switched'

export async function adoptWaitingShell(): Promise<boolean> {
  const sw = navigator.serviceWorker
  if (!import.meta.env.PROD || !sw?.controller || navigator.onLine === false) return false
  const reg = await Promise.race([sw.getRegistration(), new Promise<undefined>((r) => setTimeout(r, 300))])
  const waiting = reg?.waiting
  if (!waiting?.scriptURL.endsWith('/sw.js')) return false
  // Tried a moment ago and still waiting: do not reload in a loop, try at the next start.
  try {
    if (Date.now() - Number(sessionStorage.getItem(SWITCHED) ?? 0) < 30_000) return false
    sessionStorage.setItem(SWITCHED, String(Date.now()))
  } catch {
    return false
  }
  const switched = new Promise((r) => {
    sw.addEventListener('controllerchange', r, { once: true })
    setTimeout(r, 2000)
  })
  waiting.postMessage('skip-waiting')
  await switched
  window.location.reload()
  return true
}

/** The app drew its first screen: the start did not fail (index.html counts the ones that do). */
export function bootDone(): void {
  try {
    localStorage.removeItem('tp:boot-fails')
  } catch {
    // storage blocked: nothing was counted either
  }
}
