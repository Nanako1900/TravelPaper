/**
 * Finds Playwright without making it a dependency of the app (`npm ci` stays as it is).
 * `npm run spec:visual` runs this script through `npx -p playwright@<version>`, which puts
 * that package's `node_modules/.bin` on PATH; we resolve the package from there.
 * An installed `playwright` (for example a global one on NODE_PATH) works as well.
 */
import { existsSync } from 'node:fs'
import { createRequire } from 'node:module'
import { delimiter, dirname, join } from 'node:path'

export const PLAYWRIGHT_VERSION = '1.66.1'

export function loadPlaywright() {
  const roots = (process.env.PATH ?? '')
    .split(delimiter)
    .filter((p) => p.endsWith(join('node_modules', '.bin')))
    .map((p) => dirname(p))
  for (const root of roots) {
    if (existsSync(join(root, 'playwright', 'package.json'))) {
      const pw = createRequire(join(root, 'noop.js'))('playwright')
      const version = createRequire(join(root, 'noop.js'))('playwright/package.json').version
      return { pw, version }
    }
  }
  try {
    const req = createRequire(import.meta.url)
    return { pw: req('playwright'), version: req('playwright/package.json').version }
  } catch {
    throw new Error(
      `Playwright not found. Run through \`npm run spec:visual\` (npx -p playwright@${PLAYWRIGHT_VERSION}), ` +
        `then \`npx playwright@${PLAYWRIGHT_VERSION} install webkit\` once.`,
    )
  }
}
