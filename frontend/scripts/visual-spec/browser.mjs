/**
 * The browser side of the generator: the dev server in mock mode, a phone-sized
 * WebKit context with a frozen clock, and waiting until a page stops moving.
 */
import { join, dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { FROZEN_NOW } from './states.mjs'

const frontend = resolve(dirname(fileURLToPath(import.meta.url)), '..', '..')
export const PORT = Number(process.env.SPEC_PORT ?? 5317)

/** Freeze what moves: transitions, animations, the caret, scrollbars. */
const FREEZE_CSS = `*,*::before,*::after{transition:none!important;animation:none!important;caret-color:transparent!important;}
::-webkit-scrollbar{display:none!important;}
html{scrollbar-width:none;}`

export async function startServer() {
  const { createServer } = await import(join(frontend, 'node_modules', 'vite', 'dist', 'node', 'index.js'))
  const server = await createServer({
    root: frontend,
    configFile: join(frontend, 'vite.config.ts'),
    mode: 'development',
    server: { port: PORT, strictPort: true, host: '127.0.0.1', hmr: false },
    logLevel: 'error',
    clearScreen: false,
  })
  await server.listen()
  return server
}

export async function newContext(browser) {
  return browser.newContext({
    viewport: { width: 390, height: 844 },
    deviceScaleFactor: 2,
    locale: 'zh-CN',
    timezoneId: 'Asia/Tokyo',
    hasTouch: true,
    reducedMotion: 'reduce',
    colorScheme: 'light',
  })
}

/** Wait until the page stops changing: network quiet, fonts and images in, DOM steady. */
export async function settle(page, { skeleton = false } = {}) {
  if (skeleton) {
    await page.waitForSelector('[aria-busy="true"], .animate-pulse', { timeout: 5000 }).catch(() => undefined)
    await page.waitForTimeout(250)
    return
  }
  await page.waitForLoadState('networkidle').catch(() => undefined)
  let last = ''
  for (let i = 0; i < 40; i++) {
    const snap = await page.evaluate(async () => {
      // lazy pictures below the fold would never load for a full-page picture
      for (const img of document.querySelectorAll('img[loading="lazy"]')) img.loading = 'eager'
      await Promise.race([document.fonts.ready, new Promise((r) => setTimeout(r, 1000))])
      const imgs = [...document.images]
      const pending = imgs.filter((img) => !img.complete).length
      return `${pending}|${document.body.innerHTML.length}|${document.documentElement.scrollHeight}`
    })
    if (snap === last && snap.startsWith('0|')) break
    last = snap
    await page.waitForTimeout(250)
  }
  // decode every image so the picture does not catch one half drawn
  await page.evaluate(() =>
    Promise.race([
      Promise.all([...document.images].map((i) => i.decode().catch(() => undefined))),
      new Promise((r) => setTimeout(r, 2000)),
    ]),
  )
  await page.waitForTimeout(150)
}

export async function openState(browser, base, state) {
  const context = await newContext(browser)
  await context.addInitScript(
    ({ storage, css }) => {
      try {
        if (!sessionStorage.getItem('__spec_init')) {
          localStorage.clear()
          for (const [k, v] of Object.entries(storage)) localStorage.setItem(k, v)
          sessionStorage.setItem('__spec_init', '1')
        }
      } catch {
        /* storage not ready on about:blank */
      }
      const add = () => {
        const s = document.createElement('style')
        s.dataset.spec = 'freeze'
        s.textContent = css
        document.head.appendChild(s)
      }
      if (document.head) add()
      else document.addEventListener('DOMContentLoaded', add)
    },
    { storage: state.storage ?? {}, css: FREEZE_CSS },
  )
  const page = await context.newPage()
  page.setDefaultTimeout(8000)
  await page.clock.setFixedTime(new Date(FROZEN_NOW))
  await page.goto(base + state.route, { waitUntil: 'load' })
  await settle(page, { skeleton: state.settle === 'skeleton' && !state.actions })
  return { context, page }
}
