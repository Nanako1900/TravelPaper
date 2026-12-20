/**
 * The list of files the service worker keeps, made at build time from what
 * Vite wrote (vite.config.ts, `offlineShell`). Pure and shared with the
 * build, so it has no Node or DOM imports.
 */

/** Files that may be in the output but are never precached. */
const SKIP = new Set(['sw.js', 'mockServiceWorker.js'])

/** What a page or the home-screen icon can load: code, styles, the page, icons, the manifest, fonts. */
const KEEP = /\.(?:html|js|css|json|webmanifest|svg|png|ico|webp|woff2?)$/

function wanted(name: string): boolean {
  const base = name.split('/').at(-1) ?? name
  return !SKIP.has(name) && !base.startsWith('.') && !name.endsWith('.map') && KEEP.test(name)
}

/**
 * `bundle`: file names Vite emitted (`assets/index-abc.js`, `index.html`);
 * `publicFiles`: files copied from `public/` (`manifest.json`, `icons/x.png`).
 * Returns sorted absolute paths without duplicates.
 */
export function precacheList(bundle: readonly string[], publicFiles: readonly string[]): string[] {
  const all = [...bundle, ...publicFiles].map((n) => n.replace(/^\/+/, '').replace(/\\/g, '/')).filter(wanted)
  return [...new Set(all.map((n) => `/${n}`))].sort()
}

/** FNV-1a, 32 bits, as 8 hex digits: enough to tell two builds apart, and the same on every machine. */
export function shortHash(text: string): string {
  let h = 0x811c9dc5
  for (let i = 0; i < text.length; i++) {
    h ^= text.charCodeAt(i)
    h = Math.imul(h, 0x01000193)
  }
  return (h >>> 0).toString(16).padStart(8, '0')
}

/**
 * The worker's version: changes whenever any precached file changes. Hashed
 * file names cover the code; index.html and the public files are not hashed
 * by name, so their contents are part of it.
 */
export function shellVersion(list: readonly string[], unhashedContents: readonly string[]): string {
  return shortHash([...list, ...unhashedContents].join('\n'))
}
