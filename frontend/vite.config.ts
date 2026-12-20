/// <reference types="vitest/config" />
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { msw } from 'msw/vite'
import { createHash } from 'node:crypto'
import { readdirSync, readFileSync } from 'node:fs'
import { join, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { build, defineConfig, type Plugin } from 'vite'
import { precacheList, shellVersion } from './src/app/sw/precache.ts'

// The backend listens on :8080 in development (docs/architecture.md §9).
const backend = 'http://localhost:8080'
const proxied = ['/api', '/auth', '/mcp', '/oauth', '/.well-known']
const src = fileURLToPath(new URL('./src', import.meta.url))

/** Every file under `dir`, as paths relative to it. */
function filesIn(dir: string): string[] {
  try {
    return readdirSync(dir, { recursive: true, withFileTypes: true })
      .filter((d) => d.isFile())
      .map((d) => relative(dir, join(d.parentPath, d.name)).replace(/\\/g, '/'))
  } catch {
    return []
  }
}

/**
 * The format of what the local cache stores (app/localCache): the API types.
 * A copy written by a build with other types is dropped; a new build with the
 * same types keeps it, so an update that arrives while offline does not
 * throw away the trip (README "Offline").
 */
function cacheFormat(): string {
  const dir = join(src, 'api')
  const typeFiles = filesIn(dir)
    .filter((f) => /(^|\.)types?(\.contract)?\.ts$|schema\.gen\.ts$/.test(f))
    .sort()
  const hash = createHash('sha256')
  for (const f of typeFiles) hash.update(f).update(readFileSync(join(dir, f)))
  return hash.digest('hex').slice(0, 12)
}

/**
 * Builds `sw.js` next to the app (README "Offline"): the list of this build's
 * files is taken from what Vite wrote, never typed by hand. `VITE_SW=off`
 * builds the kill-switch worker instead (unregisters itself, deletes its caches).
 */
function offlineShell(): Plugin {
  let outDir = 'dist'
  let publicDir = ''
  let list: string[] = []
  let version = ''
  return {
    name: 'travelpaper-offline-shell',
    apply: 'build',
    configResolved(config) {
      outDir = resolve(config.root, config.build.outDir)
      publicDir = config.publicDir
    },
    // After every plugin has emitted (index.html comes last).
    writeBundle(_options, bundle) {
      const publics = filesIn(publicDir)
      list = precacheList(Object.keys(bundle), publics)
      const html = bundle['index.html']
      const unhashed = [
        html && html.type === 'asset' ? String(html.source) : '',
        ...publics.map((f) => readFileSync(join(publicDir, f)).toString('base64')),
      ]
      version = shellVersion(list, unhashed)
    },
    async closeBundle() {
      await build({
        configFile: false,
        logLevel: 'warn',
        define: {
          __PRECACHE__: JSON.stringify(list),
          __SHELL_VERSION__: JSON.stringify(version),
          __SW_KILL__: JSON.stringify(process.env.VITE_SW === 'off'),
        },
        build: {
          outDir,
          emptyOutDir: false,
          copyPublicDir: false,
          minify: true,
          lib: {
            entry: join(src, 'app/sw/worker.ts'),
            formats: ['iife'],
            name: 'tpShellWorker',
            fileName: () => 'sw.js',
          },
        },
      })
    },
  }
}

/**
 * `vite dev` has no service worker, but a phone or browser may still hold one
 * from an earlier `npm run preview` on the same address. Its next update check
 * gets this worker, which removes it and its caches (the same kill switch
 * `VITE_SW=off` builds), instead of the dev server's index.html.
 */
const DEV_KILL_WORKER = `self.addEventListener('install', () => self.skipWaiting())
self.addEventListener('activate', (e) => e.waitUntil(caches.keys()
  .then((names) => Promise.all(names.filter((n) => n.startsWith('tp-shell-')).map((n) => caches.delete(n))))
  .then(() => self.registration.unregister())))`

function devNoShell(): Plugin {
  return {
    name: 'travelpaper-dev-no-shell',
    apply: 'serve',
    configureServer(server) {
      server.middlewares.use('/sw.js', (_req, res) => {
        res.setHeader('Content-Type', 'text/javascript')
        res.setHeader('Cache-Control', 'no-store')
        res.end(DEV_KILL_WORKER)
      })
    },
  }
}

export default defineConfig(({ mode }) => ({
  define: { __CACHE_FORMAT__: JSON.stringify(cacheFormat()) },
  plugins: [
    react(),
    tailwindcss(),
    // Serves /mockServiceWorker.js during `npm run dev` only; never emitted into dist.
    { ...msw({ mode: 'worker-only' }), apply: 'serve' },
    offlineShell(),
    devNoShell(),
  ],
  resolve: {
    alias: { '@': src },
  },
  // `npm run build:mock` (mocks inside the page, for trying the offline app): its own folder, never dist/.
  build: mode === 'mock' ? { outDir: 'dist-mock' } : {},
  preview: mode === 'mock' ? { port: 5211 } : {},
  server: {
    port: 5173,
    proxy: Object.fromEntries(proxied.map((p) => [p, { target: backend, changeOrigin: false }])),
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
    css: false,
    restoreMocks: true,
  },
}))
