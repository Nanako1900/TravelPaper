// 网页版的假数据后端（frontend/src/mocks）原样跑成一个本机 HTTP 服务，给 App 的界面测试和截图用。
//
// 网页版的逐页规格（docs/design/reference/）就是用这套假数据截的，App 连它，两边的数据就一致。
// 只读 frontend/ 的源码，不改它。需要先在 frontend/ 里 `npm ci`。
//
//   node ios/Tools/MockServer/server.mjs [--port 5318]
//
// 控制接口（只给测试用）：
//   POST /__mock/reset  {"scenario":"default","tripDay":"1 16:00","cover":"bright","now":"2026-12-01T10:00:00+09:00"}
//     重新载入假数据（回到示例之旅的初始状态），再按参数设场景、行程中的某一天、封面和时钟。
//     不带 tripDay 和 now 时，时钟固定在规格的那一刻：2026-12-01 10:00（东京）。
//   GET  /__mock/health
import { createServer as createHttpServer } from 'node:http'
import { dirname, resolve } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { createRequire } from 'node:module'

const here = dirname(fileURLToPath(import.meta.url))
const frontend = resolve(here, '../../../frontend')
const require = createRequire(resolve(frontend, 'package.json'))
const { createServer: createViteServer } = await import(pathToFileURL(require.resolve('vite')).href)
const { getResponse } = await import(pathToFileURL(require.resolve('msw')).href)

const SPEC_NOW = '2026-12-01T10:00:00+09:00'
const port = Number(process.argv[process.argv.indexOf('--port') + 1]) || 5318

// 规格截图时浏览器的时钟是固定的（Playwright clock），假数据按「今天」排日期。
// 这里同样把整个进程的「现在」固定住：不带参数的 new Date() 和 Date.now() 都返回设定的时刻。
const RealDate = Date
let fixedAt = new RealDate(SPEC_NOW).getTime()
class FixedDate extends RealDate {
  constructor(...args) {
    if (args.length === 0) super(fixedAt)
    else super(...args)
  }
  static now() {
    return fixedAt
  }
}
globalThis.Date = FixedDate

// 假数据只在 localStorage 里读开发用的开关；Node 里给它一个内存版。
const memory = new Map()
globalThis.localStorage ??= {
  getItem: (k) => (memory.has(k) ? memory.get(k) : null),
  setItem: (k, v) => memory.set(k, String(v)),
  removeItem: (k) => memory.delete(k),
  clear: () => memory.clear(),
}

const vite = await createViteServer({
  root: frontend,
  configFile: false,
  logLevel: 'error',
  appType: 'custom',
  server: { middlewareMode: true, hmr: false, ws: false, watch: null },
  resolve: { alias: { '@': resolve(frontend, 'src') } },
})

let handlers = []

async function load(settings = {}) {
  fixedAt = new RealDate(settings.now ?? SPEC_NOW).getTime()
  vite.moduleGraph.invalidateAll()
  const mod = (p) => vite.ssrLoadModule(p)
  handlers = (await mod('/src/mocks/handlers/index.ts')).handlers
  const { setScenario } = await mod('/src/mocks/scenario.ts')
  const { seedDepartures } = await mod('/src/mocks/fixtures/departures.ts')
  const { applyDevTripDay } = await mod('/src/mocks/devClock.ts')
  const { applyDevCover } = await mod('/src/mocks/devCover.ts')
  const { setNow } = await mod('/src/lib/clock.ts')

  setNow(new Date(settings.now ?? SPEC_NOW))
  const scenario = settings.scenario ?? 'default'
  setScenario(scenario)
  if (scenario === 'departures') seedDepartures()
  if (settings.tripDay) applyDevTripDay(String(settings.tripDay))
  if (settings.cover) applyDevCover(String(settings.cover))
}

async function readBody(req) {
  const chunks = []
  for await (const chunk of req) chunks.push(chunk)
  return Buffer.concat(chunks)
}

function json(res, status, value) {
  res.writeHead(status, { 'Content-Type': 'application/json' })
  res.end(JSON.stringify(value))
}

await load()

const server = createHttpServer(async (req, res) => {
  try {
    const url = new URL(req.url ?? '/', `http://127.0.0.1:${port}`)
    const body = await readBody(req)
    if (url.pathname === '/__mock/health') return json(res, 200, { status: 'ok' })
    if (url.pathname === '/__mock/reset' && req.method === 'POST') {
      await load(body.length ? JSON.parse(body.toString('utf8')) : {})
      return json(res, 200, { status: 'ok' })
    }
    const headers = new Headers()
    for (const [k, v] of Object.entries(req.headers)) {
      if (typeof v === 'string') headers.set(k, v)
      else if (Array.isArray(v)) for (const one of v) headers.append(k, one)
    }
    const request = new Request(url, {
      method: req.method,
      headers,
      body: req.method === 'GET' || req.method === 'HEAD' || body.length === 0 ? undefined : body,
    })
    const response = await getResponse(handlers, request)
    if (!response) {
      return json(res, 404, { error: { code: 'not_found', message: 'not found', details: {} } })
    }
    const out = {}
    response.headers.forEach((v, k) => {
      out[k] = v
    })
    res.writeHead(response.status, out)
    res.end(Buffer.from(await response.arrayBuffer()))
  } catch (err) {
    console.error('[mock]', err)
    json(res, 500, { error: { code: 'internal', message: 'internal', details: {} } })
  }
})

server.listen(port, '127.0.0.1', () => {
  console.log(`mock backend on http://127.0.0.1:${port}`)
})
