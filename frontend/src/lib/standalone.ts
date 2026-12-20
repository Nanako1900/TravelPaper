/**
 * Opened from the home screen: full screen, without the browser's bars
 * (no back, reload, address bar, share or print menu). iOS Safari says so
 * through `navigator.standalone`; other browsers through the display mode.
 */
export function isStandalone(): boolean {
  if (typeof window === 'undefined') return false
  const nav = window.navigator as Navigator & { standalone?: boolean }
  if (nav.standalone === true) return true
  return window.matchMedia?.('(display-mode: standalone)').matches ?? false
}
