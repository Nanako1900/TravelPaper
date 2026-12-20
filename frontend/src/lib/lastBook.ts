/**
 * The book opened last on this device, so the home-screen app can start in it
 * (README "Local cache"). Forgotten on logout, when someone else logs in, and
 * when that book turns out to be gone or closed to me.
 */
const KEY = 'tp:last-book'

export function rememberLastBook(bookId: string): void {
  try {
    window.localStorage.setItem(KEY, bookId)
  } catch {
    // Storage full or blocked: the app then starts at 我的旅书, as before.
  }
}

export function lastBook(): string | null {
  try {
    return window.localStorage.getItem(KEY)
  } catch {
    return null
  }
}

export function forgetLastBook(): void {
  try {
    window.localStorage.removeItem(KEY)
  } catch {
    // nothing stored
  }
}
