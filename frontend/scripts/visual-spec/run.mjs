/**
 * Visual spec generator: renders the web app's mock mode in WebKit at 390×844
 * (@2x) and writes, for every page state in states.mjs, a clean screenshot,
 * an annotated one and a table of measurements, into docs/design/reference/.
 * Then the per-component sheets (components.mjs) and the index.
 *
 *   npm run spec:visual                       # everything
 *   npm run spec:visual -- --only today       # states whose file name contains "today"
 *   npm run spec:visual -- --no-components
 *   npm run spec:visual -- --index-only       # only README.md, after editing readme-text.md
 *
 * See docs/design/reference/README.md for what comes out and how it is kept reproducible.
 */
import { existsSync, mkdirSync, readdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs'
import { dirname, join, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { openState, PORT, settle, startServer } from './browser.mjs'
import { annotateInPage, clearAnnotations, collectInPage, pinForFullPage, rectsInPage } from './collect.mjs'
import { componentSpecs, writeComponents } from './components.mjs'
import { writeIndex } from './indexPage.mjs'
import { stateMarkdown } from './markdown.mjs'
import { loadPlaywright, PLAYWRIGHT_VERSION } from './playwright.mjs'
import { squeezePng } from './pngsqueeze.mjs'
import { SEGMENTS, states } from './states.mjs'
import { readTokens, TokenNamer } from './tokens.mjs'

const here = dirname(fileURLToPath(import.meta.url))
const frontend = resolve(here, '..', '..')
const outRoot = resolve(frontend, '..', 'docs', 'design', 'reference')

const args = process.argv.slice(2)
const only = args.includes('--only') ? args[args.indexOf('--only') + 1] : null
const withComponents = !args.includes('--no-components')

/** Pages taller than this get an annotated picture of their top part only (size budget, README). */
const LONG_PAGE = 2000
const ANNOTATE_TOP = 1688

const SHARED = { base: `http://127.0.0.1:${PORT}` }

async function captureState(browser, state, tokens) {
  const { context, page } = await openState(browser, SHARED.base, state)
  try {
    if (state.actions) {
      await state.actions(page, { settle: (o) => settle(page, o), base: SHARED.base })
      await settle(page, { skeleton: state.settle === 'skeleton' })
    }
    // errors come after the query's retries: wait for what the state is about
    if (state.waitFor) {
      await page.locator(state.waitFor).first().waitFor({ state: 'visible', timeout: 30_000 })
      await settle(page)
    }
    // a state about one part of a long page: measure that part and picture the screen it is on
    if (state.focus) {
      const part = await state.focus(page)
      await part.evaluate((el) => {
        el.setAttribute('data-spec-scope', '1')
        window.scrollTo(0, el.getBoundingClientRect().top + window.scrollY - 8)
      })
      await page.waitForTimeout(200)
    } else await page.evaluate(() => window.scrollTo(0, 0))
    const dir = join(outRoot, state.segment)
    mkdirSync(dir, { recursive: true })
    const data = await page.evaluate(collectInPage, {
      scope: state.focus ? '[data-spec-scope]' : (state.scope ?? null),
      maxNodes: state.maxNodes ?? 60,
      includeRoot: Boolean(state.scope || state.focus),
    })
    if (data.error) throw new Error(data.error)
    const fullPage = state.fullPage !== false && !state.focus && data.doc.h > 844
    let pinned = []
    if (fullPage) {
      pinned = await page.evaluate(pinForFullPage)
      const now = await page.evaluate(rectsInPage)
      data.nodes.forEach((n, i) => (n.drawRect = now[i]))
    }
    const png = join(dir, `${state.file}.png`)
    const annotated = join(dir, `${state.file}.annotated.png`)
    // WebKit widens a full-page picture to the content of sideways scrollers: clip to the viewport width
    const clip = fullPage ? { x: 0, y: 0, width: 390, height: data.doc.h } : undefined
    await page.screenshot({ path: png, fullPage, clip, animations: 'disabled', caret: 'hide' })
    await page.evaluate(annotateInPage, data.nodes)
    // the annotated copy at 1x keeps the folder small; numbers stay readable. On a very long
    // page only the top is annotated (the table still covers the whole page).
    const annotateTop = fullPage && data.doc.h > LONG_PAGE ? ANNOTATE_TOP : null
    const aClip = annotateTop ? { x: 0, y: 0, width: 390, height: annotateTop } : clip
    await page.screenshot({
      path: annotated,
      fullPage,
      clip: aClip,
      animations: 'disabled',
      caret: 'hide',
      scale: 'css',
    })
    squeezePng(png)
    squeezePng(annotated)
    await page.evaluate(clearAnnotations)
    const namer = new TokenNamer(tokens)
    const seg = SEGMENTS.find((s) => s.id === state.segment)
    const md = stateMarkdown({
      state,
      data,
      namer,
      pinned: pinned.length > 0,
      segmentTitle: seg ? `${seg.title}（${seg.id}）` : state.segment,
      files: { png: `${state.file}.png`, annotated: `${state.file}.annotated.png` },
      annotateTop,
    })
    writeFileSync(join(dir, `${state.file}.md`), md)
    // the same numbers for scripts (checking an iOS screenshot, finding inconsistencies)
    // compact: empty, false and null fields are left out
    const raw = data.nodes.map(({ drawRect: _d, ...n }) => n)
    const json = JSON.stringify({ route: state.route, doc: data.doc, nodes: raw }, (_k, v) =>
      v === null || v === false || v === '' ? undefined : v,
    )
    writeFileSync(join(dir, `${state.file}.json`), `${json.replace(/\},\{"id"/g, '},\n{"id"')}\n`)
    return { ok: true, rows: data.nodes.length, height: data.doc.h }
  } finally {
    await context.close()
  }
}

function withTimeout(promise, ms) {
  let timer
  return Promise.race([
    promise,
    new Promise((_, reject) => (timer = setTimeout(() => reject(new Error(`timed out after ${ms} ms`)), ms))),
  ]).finally(() => clearTimeout(timer))
}

function folderSize(dir) {
  let total = 0
  for (const e of readdirSync(dir, { withFileTypes: true })) {
    const p = join(dir, e.name)
    total += e.isDirectory() ? folderSize(p) : statSync(p).size
  }
  return total
}

/** `--index-only`: rebuild README.md from what is on disk (after editing readme-text.md). */
function indexFromDisk(version) {
  const results = states.map((state) => {
    const f = join(outRoot, state.segment, `${state.file}.json`)
    if (!existsSync(f)) return { state, ok: false, error: '还没有生成' }
    return { state, ok: true, rows: JSON.parse(readFileSync(f, 'utf8')).nodes.length }
  })
  writeIndex({ outRoot, results, playwrightVersion: version })
}

async function main() {
  if (args.includes('--index-only')) return indexFromDisk(PLAYWRIGHT_VERSION)
  const { pw, version } = loadPlaywright()
  const tokens = readTokens(join(frontend, 'src', 'styles', 'index.css'))
  const selected = states.filter((s) => !only || s.file.includes(only) || s.segment === only)
  const server = await startServer()
  if (!only) {
    for (const seg of [...SEGMENTS.map((s) => s.id), 'components'])
      rmSync(join(outRoot, seg), { recursive: true, force: true })
  }
  const browser = await pw.webkit.launch()
  const results = []
  try {
    for (const state of selected) {
      const t0 = Date.now()
      try {
        const r = await withTimeout(captureState(browser, state, tokens), 90_000)
        results.push({ state, ...r })
        console.log(`✓ ${state.segment}/${state.file}  ${r.rows} rows  ${Date.now() - t0} ms`)
      } catch (err) {
        results.push({ state, ok: false, error: String(err?.message ?? err).split('\n')[0] })
        console.log(`✗ ${state.segment}/${state.file}  ${String(err?.message ?? err).split('\n')[0]}`)
      }
    }
    if (withComponents && (!only || only === 'components')) {
      await writeComponents({
        browser,
        base: SHARED.base,
        outDir: join(outRoot, 'components'),
        tokens,
        specs: componentSpecs,
      })
      console.log('✓ components')
    }
  } finally {
    await browser.close()
    await server.close()
  }
  if (!only) writeIndex({ outRoot, results, playwrightVersion: version })
  const failed = results.filter((r) => !r.ok)
  console.log(
    `${results.length - failed.length}/${results.length} states · ${(folderSize(outRoot) / 1024 / 1024).toFixed(1)} MB in ${relative(process.cwd(), outRoot)}`,
  )
  if (failed.length) process.exitCode = 1
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) await main()
