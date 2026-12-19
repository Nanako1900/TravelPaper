/**
 * jsdom answers `(min-width: 1024px)` with true (its window is 1024px wide)
 * and ignores innerWidth changes. The shared setup installs this fake
 * `matchMedia` and resets it to a phone (390px) before every test; a test
 * that needs the desktop layout calls `setViewport(1280)`.
 *
 * Only `min-width` / `max-width` queries are understood. Listeners are told
 * when a switch flips their query, so a test may switch after rendering.
 */

export const PHONE_WIDTH = 390

let width = PHONE_WIDTH
const lists = new Set<FakeMediaQueryList>()

function evaluate(query: string, w: number): boolean {
  const min = /min-width:\s*(\d+)px/.exec(query)
  const max = /max-width:\s*(\d+)px/.exec(query)
  if (!min && !max) return false
  return (!min || w >= Number(min[1])) && (!max || w <= Number(max[1]))
}

class FakeMediaQueryList extends EventTarget implements MediaQueryList {
  readonly media: string
  onchange: ((this: MediaQueryList, ev: MediaQueryListEvent) => unknown) | null = null
  private last: boolean

  constructor(query: string) {
    super()
    this.media = query
    this.last = evaluate(query, width)
  }

  get matches(): boolean {
    return evaluate(this.media, width)
  }

  addListener(cb: ((this: MediaQueryList, ev: MediaQueryListEvent) => unknown) | null): void {
    if (cb) this.addEventListener('change', cb as EventListener)
  }

  removeListener(cb: ((this: MediaQueryList, ev: MediaQueryListEvent) => unknown) | null): void {
    if (cb) this.removeEventListener('change', cb as EventListener)
  }

  /** Fire `change` if the answer flipped since the last time. */
  sync(): void {
    const now = this.matches
    if (now === this.last) return
    this.last = now
    this.dispatchEvent(new Event('change'))
  }
}

function matchMedia(query: string): MediaQueryList {
  const list = new FakeMediaQueryList(query)
  lists.add(list)
  return list
}

/** Pretend the window is `w` pixels wide. */
export function setViewport(w: number): void {
  width = w
  for (const list of lists) list.sync()
}

/** Called by src/test/setup.ts. */
export function installViewport(): void {
  Object.defineProperty(window, 'matchMedia', { configurable: true, writable: true, value: matchMedia })
}

/** Called by src/test/setup.ts before every test. */
export function resetViewport(): void {
  lists.clear()
  width = PHONE_WIDTH
}
