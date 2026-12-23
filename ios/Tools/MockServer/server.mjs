// 网页版的假数据后端（frontend/src/mocks）原样跑成一个本机 HTTP 服务，给 App 的界面测试和截图用。
//
// 网页版的逐页规格（docs/design/reference/）就是用这套假数据截的，App 连它，两边的数据就一致。
// 只读 frontend/ 的源码，不改它。需要先在 frontend/ 里 `npm ci`。
//
//   node ios/Tools/MockServer/server.mjs [--port 5318] [--host 127.0.0.1] [--log-requests] [--delay 毫秒]
//
// --host：默认只有这台 Mac 自己能连。真机要连时写 0.0.0.0（同一个网络里谁都能连，只有虚构的示例数据），用完停掉。
// --log-requests：每个请求回答完记一行（时刻、方法、路径、状态、用了多少毫秒），给 CI 失败时查。
// 不记查询参数、请求头和内容；没等到回答就断开的记 `closed`。
// --delay：每个接口都晚这么久才回答，在本机上模仿慢的 CI 机器。
//
// 控制接口（只给测试用）：
//   POST /__mock/reset  {"scenario":"default","tripDay":"1 16:00","cover":"bright","now":"2026-12-01T10:00:00+09:00"}
//     重新载入假数据（回到示例之旅的初始状态），再按参数设场景、行程中的某一天、封面和时钟。
//     不带 tripDay 和 now 时，时钟固定在规格的那一刻：2026-12-01 10:00（东京）。
//     带 "uploadsDown":true 时，传附件一律回答 503（像服务器忙），直到下面这个接口放开。
//   POST /__mock/uploads  {"down":false}
//     带 "photosHeldAfter":3 时，图册收下前 3 张的原件，之后的都扣着不回答，直到下面这个接口放行：
//     「传到一半」因此停在那里，测试不用碰时机。
//   POST /__mock/photos  {"held":false}
//   POST /__mock/sent    {"amount":50000}   阿树刚在自己手机上标了一笔已转给小禾（分）
//   POST /__mock/held    {}                 等确认的 AI 改动都已经在别处处理掉了
//   POST /__mock/refunds {"down":false}    重置时带 "refundsDown":true 的话，退税清单一律 503，直到这里放开
//   POST /__mock/lose    {}                 下一笔账记上，回答丢掉；同一个幂等键再来时照回那一次的
//   GET  /__mock/health
//
// 开发登录：网页的假数据不管填什么名字都是阿树。这里名字和书里一位登录过的同行人一样时（阿树、小禾），登录的就是那位，
// 每本书的 `me` 是他自己。一次只有一个人登录着；恢复假数据后又是阿树。
//
// App 的正式登录（契约的 AppSession）：网页的假数据里没有，这里照契约做了一份假的，登录的人总是阿树。
//
// 网页的假数据还没有的账本新接口和字段（记收款、`transfer_received`、`refund_summary`）在 ledger.mjs 里照契约补上。
// 恢复时带 `"me":"小禾"`：一开始登录的就是小禾。带 `"refundGaps":true`：多两笔韩元的退税，一笔缺汇率，一笔不知道门槛。
//
// 日程和旅行日期里网页的假数据还没有的规矩（住宿和交通按合并改、挪动时住宿跟着挪、日期外面有内容时拒绝）在 itinerary.mjs 里补上。
// 恢复时带 `"emptyTrip":"both"`：行程一项都没有，阿树和小禾的 AI 各有一组改动在等确认；`"theirs"` 时只有小禾的。
//
// 和网页假数据的一处不同：示例封面是画出来的 SVG，而契约里图片只有 JPEG 和 PNG（App 也解不了 SVG）。
// 这里把 SVG 的图片转成 PNG 再发（macOS 的 qlmanage 画、sips 裁到原尺寸），附件的 `mime` 也写成 image/png。
// 转不了时原样发 SVG。
import { execFileSync } from 'node:child_process'
import { createHash, randomBytes } from 'node:crypto'
import { mkdtempSync, readFileSync, writeFileSync } from 'node:fs'
import { createServer as createHttpServer } from 'node:http'
import { tmpdir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { createRequire } from 'node:module'
import { Script } from 'node:vm'
import { emptyTrip, itinerary, settleHeld } from './itinerary.mjs'
import { addRefundGaps, markSent, receive, refundSummary, withReceived } from './ledger.mjs'

const here = dirname(fileURLToPath(import.meta.url))
const frontend = resolve(here, '../../../frontend')
const require = createRequire(resolve(frontend, 'package.json'))
const { build } = await import(pathToFileURL(require.resolve('vite')).href)
const { getResponse } = await import(pathToFileURL(require.resolve('msw')).href)

const SPEC_NOW = '2026-12-01T10:00:00+09:00'
const port = Number(process.argv[process.argv.indexOf('--port') + 1]) || 5318
const host = process.argv.includes('--host') ? process.argv[process.argv.indexOf('--host') + 1] : '127.0.0.1'
const logRequests = process.argv.includes('--log-requests')
const delayMs = Number(process.argv[process.argv.indexOf('--delay') + 1]) || 0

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

// 网页的假数据代码在启动时打成一份，每次恢复只在内存里重新执行一遍（模块里的状态就回到最初）。
// 以前每次恢复都从磁盘重新读、重新转译：CI 上模拟器刚开机抢磁盘和 CPU 时，一次要几秒，最长见过 59 秒，测试就超时了。
const ENTRY = 'virtual:tp-mock'
const { output } = await build({
  root: frontend,
  configFile: false,
  logLevel: 'error',
  mode: 'development',
  resolve: { alias: { '@': resolve(frontend, 'src') } },
  ssr: { noExternal: true },
  plugins: [
    {
      name: 'tp-mock-entry',
      resolveId: (id) => (id === ENTRY ? `\0${ENTRY}` : null),
      load: (id) =>
        id === `\0${ENTRY}`
          ? `export { handlers } from '/src/mocks/handlers/index.ts'
             export { setScenario } from '/src/mocks/scenario.ts'
             export { seedDepartures } from '/src/mocks/fixtures/departures.ts'
             export { applyDevTripDay } from '/src/mocks/devClock.ts'
             export { applyDevCover } from '/src/mocks/devCover.ts'
             export { db, commit, bumped, bookMembers, viewBook } from '/src/mocks/db.ts'
             export { apiError, guardBook, guardWrite, readBody, written } from '/src/mocks/http.ts'
             export { idempotent } from '/src/mocks/idempotency.ts'
             export { newId } from '/src/mocks/ids.ts'
             export { SAMPLE } from '/src/mocks/fixtures/sampleTrip.ts'
             export { JP_RULES, balanceSummary, bookExpenses, bookTransfers, canSee, ratesOf, viewTransfer } from '/src/mocks/ledger.ts'
             export { paidShares, pendingRefundOf, taxExcluded } from '/src/features/ledger/engine/index.ts'
             export { setNow } from '/src/lib/clock.ts'`
          : null,
    },
  ],
  build: {
    ssr: true,
    write: false,
    minify: false,
    copyPublicDir: false,
    rollupOptions: { input: ENTRY, output: { format: 'cjs', codeSplitting: false } },
  },
})
const chunks = output.filter((o) => o.type === 'chunk')
if (chunks.length !== 1) throw new Error(`expected one chunk, got ${chunks.length}`)
const run = new Script(`(function (module, exports, require) {${chunks[0].code}\n})`, { filename: 'tp-mock.js' }).runInThisContext()

/** 从头执行一遍网页的假数据代码。 */
function freshMocks() {
  const module = { exports: {} }
  run(module, module.exports, require)
  return module.exports
}

let handlers = []
let mocks = null
let first = { account: '', members: new Set() } // 假数据一开始登录的那个人（阿树）
let uploadsDown = false
let loseNext = false
let refundsDown = false
const lostAnswers = new Map() // 幂等键 -> 那一次的回答
let photosLeft = Infinity // 还收几张原件，之后的扣着
let heldPhotos = []

function releasePhotos() {
  photosLeft = Infinity
  for (const go of heldPhotos) go()
  heldPhotos = []
}

// App 的正式登录：等着换的授权码，和发出去的令牌。
const appCodes = new Map() // code -> code_challenge
const appTokens = new Set()

const unauthenticated = (res) => json(res, 401, { error: { code: 'unauthenticated', message: 'x', details: {} } })

/** 假的 B9。处理了就返回 true；带着有效令牌的请求补上网页会话的 CSRF 头，交给网页的假后端。 */
async function appSession(url, req, res, headers, body) {
  if (url.pathname === '/auth/login' && url.searchParams.get('client') === 'ios') {
    const q = (name) => url.searchParams.get(name) ?? ''
    const redirect = q('redirect_uri')
    if (!/^[A-Za-z][A-Za-z0-9.-]*:\/login\/callback$/.test(redirect) || q('code_challenge_method') !== 'S256') {
      json(res, 400, { error: { code: 'invalid_request', message: 'x', details: {} } })
      return true
    }
    const code = randomBytes(16).toString('hex')
    appCodes.set(code, q('code_challenge'))
    res.writeHead(302, { Location: `${redirect}?${new URLSearchParams({ code, state: q('state') })}` })
    res.end()
    return true
  }
  if (url.pathname === '/auth/app-sessions' && req.method === 'POST') {
    const input = JSON.parse(body.toString('utf8'))
    const challenge = appCodes.get(input.code)
    appCodes.delete(input.code)
    const made = createHash('sha256').update(String(input.code_verifier)).digest('base64url')
    if (!challenge || made !== challenge || input.client !== 'ios') {
      unauthenticated(res)
      return true
    }
    const login = new Request(new URL('/auth/dev-login', url), {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: '阿树' }),
    })
    await getResponse(handlers, login)
    const token = `tpapp.${randomBytes(32).toString('base64url')}`
    appTokens.add(token)
    json(res, 200, { token })
    return true
  }
  const bearer = /^Bearer (.+)$/.exec(headers.get('authorization') ?? '')?.[1]
  if (!bearer) return false
  if (!appTokens.has(bearer)) {
    unauthenticated(res)
    return true
  }
  headers.set('X-TP-CSRF', 'mock-csrf-token')
  if (url.pathname === '/auth/logout') appTokens.delete(bearer)
  return false
}

function load(settings = {}) {
  appCodes.clear()
  appTokens.clear()
  uploadsDown = settings.uploadsDown === true
  loseNext = false
  lostAnswers.clear()
  refundsDown = settings.refundsDown === true
  releasePhotos()
  photosLeft = settings.photosHeldAfter ?? Infinity
  fixedAt = new RealDate(settings.now ?? SPEC_NOW).getTime()
  mocks = freshMocks()
  handlers = mocks.handlers
  const { setScenario, seedDepartures, applyDevTripDay, applyDevCover, setNow } = mocks

  setNow(new Date(settings.now ?? SPEC_NOW))
  const scenario = settings.scenario ?? 'default'
  setScenario(scenario)
  if (scenario === 'departures') seedDepartures()
  if (settings.tripDay) applyDevTripDay(String(settings.tripDay))
  if (settings.cover) applyDevCover(String(settings.cover))
  if (settings.refundGaps) addRefundGaps(mocks)
  if (settings.emptyTrip) emptyTrip(mocks, settings.emptyTrip)
  first = { account: mocks.db.user.id, members: new Set(mocks.db.books.map((b) => b.me)) }
  if (settings.me) signInAs(String(settings.me))
}

/** 开发登录成功之后：名字是书里一位登录过的同行人，就换成他看到的书。账号的标识也换，App 才当成另一个人。 */
function signInAs(name) {
  const db = mocks.db
  const members = db.members.filter((m) => m.claimed && m.name === name)
  if (members.length === 0) return
  const same = members.some((m) => first.members.has(m.id))
  db.user = { ...db.user, id: same ? first.account : members[0].id }
  for (const book of db.books) {
    const mine = members.find((m) => m.book_id === book.id)
    if (mine) book.me = mine.id
  }
}

/** 网页的假数据还没有 `refund_summary` 时补上，旧的 `pending_refunds` 也改成不含没到门槛的（契约 0.13）。网页自己给了就不动。 */
function withRefundSummary(url, value) {
  if (value.refund_summary) return value
  const id = url.pathname.split('/').at(-2)
  const { summary, payers, visible } = refundSummary(mocks, mocks.viewBook(mocks.db.books.find((b) => b.id === id)))
  const out = { ...value, refund_summary: summary }
  if (!value.balances) return out
  const amount = (n) => ({ ...value.pending_refunds, amount: n })
  const balances = value.balances.map((b) => ({ ...b, pending_refunds: amount(payers.get(b.member_id) ?? 0) }))
  return { ...out, balances, pending_refunds: amount(visible) }
}

async function readBody(req) {
  const chunks = []
  for await (const chunk of req) chunks.push(chunk)
  return Buffer.concat(chunks)
}

const pngCache = new Map() // sha1 of the SVG -> PNG bytes
const scratch = mkdtempSync(join(tmpdir(), 'tp-mock-'))

/** SVG bytes as a PNG of the same size, or null when this machine cannot draw it. */
function svgToPng(svg) {
  const key = createHash('sha1').update(svg).digest('hex')
  if (pngCache.has(key)) return pngCache.get(key)
  let png = null
  try {
    const text = svg.toString('utf8')
    const width = Number(/<svg[^>]*\swidth="(\d+)"/.exec(text)?.[1]) || 1200
    const height = Number(/<svg[^>]*\sheight="(\d+)"/.exec(text)?.[1]) || 800
    const file = join(scratch, `${key}.svg`)
    writeFileSync(file, svg)
    execFileSync('qlmanage', ['-t', '-s', String(Math.max(width, height)), '-o', scratch, file], { stdio: 'ignore' })
    execFileSync('sips', ['-c', String(height), String(width), '--cropOffset', '0', '0', `${file}.png`], {
      stdio: 'ignore',
    })
    png = readFileSync(`${file}.png`)
  } catch {
    png = null
  }
  pngCache.set(key, png)
  return png
}

function json(res, status, value) {
  res.writeHead(status, { 'Content-Type': 'application/json' })
  res.end(JSON.stringify(value))
}

/** One line per finished request: real time, method, path without the query, status, duration. */
function logWhenDone(req, res) {
  const started = performance.now()
  const path = (req.url ?? '/').split('?')[0]
  let done = false
  const line = (status) => {
    if (done) return
    done = true
    const at = new RealDate().toISOString().slice(11, 23)
    console.log(`${at} ${req.method} ${path} ${status} ${Math.round(performance.now() - started)}ms`)
  }
  res.on('finish', () => line(res.statusCode))
  res.on('close', () => line('closed'))
}

load()

const server = createHttpServer(async (req, res) => {
  if (logRequests) logWhenDone(req, res)
  try {
    const url = new URL(req.url ?? '/', `http://127.0.0.1:${port}`)
    const body = await readBody(req)
    if (url.pathname === '/__mock/health') return json(res, 200, { status: 'ok' })
    if (url.pathname === '/__mock/reset' && req.method === 'POST') {
      load(body.length ? JSON.parse(body.toString('utf8')) : {})
      return json(res, 200, { status: 'ok' })
    }
    if (url.pathname === '/__mock/uploads' && req.method === 'POST') {
      uploadsDown = JSON.parse(body.toString('utf8')).down === true
      return json(res, 200, { status: 'ok' })
    }
    if (url.pathname === '/__mock/sent' && req.method === 'POST') {
      markSent(mocks, JSON.parse(body.toString('utf8')).amount)
      return json(res, 200, { status: 'ok' })
    }
    if (url.pathname === '/__mock/refunds' && req.method === 'POST') {
      refundsDown = JSON.parse(body.toString('utf8')).down === true
      return json(res, 200, { status: 'ok' })
    }
    if (url.pathname === '/__mock/lose' && req.method === 'POST') {
      loseNext = true
      return json(res, 200, { status: 'ok' })
    }
    if (url.pathname === '/__mock/held' && req.method === 'POST') {
      settleHeld(mocks)
      return json(res, 200, { status: 'ok' })
    }
    if (url.pathname === '/__mock/photos' && req.method === 'POST') {
      if (JSON.parse(body.toString('utf8')).held === false) releasePhotos()
      return json(res, 200, { status: 'ok' })
    }
    if (req.method === 'PUT' && /\/album\/photos\/[^/]+\/content$/.test(url.pathname) && --photosLeft < 0) {
      await new Promise((go) => heldPhotos.push(go))
    }
    if (refundsDown && url.pathname.endsWith('/tax-refunds')) {
      return json(res, 503, { error: { code: 'unavailable', message: 'x', details: {} } })
    }
    if (uploadsDown && req.method === 'POST' && url.pathname.endsWith('/attachments')) {
      return json(res, 503, { error: { code: 'unavailable', message: 'x', details: {} } })
    }
    const recording = req.method === 'POST' && /^\/api\/v1\/books\/[^/]+\/expenses$/.test(url.pathname)
    const lost = recording && lostAnswers.get(req.headers['idempotency-key'])
    if (lost) {
      res.writeHead(lost.status, lost.out)
      return res.end(lost.bytes)
    }
    if (delayMs) await new Promise((done) => setTimeout(done, delayMs))
    const headers = new Headers()
    for (const [k, v] of Object.entries(req.headers)) {
      if (typeof v === 'string') headers.set(k, v)
      else if (Array.isArray(v)) for (const one of v) headers.append(k, one)
    }
    if (await appSession(url, req, res, headers, body)) return
    const request = new Request(url, {
      method: req.method,
      headers,
      body: req.method === 'GET' || req.method === 'HEAD' || body.length === 0 ? undefined : body,
    })
    const received = req.method === 'POST' && /^\/api\/v1\/books\/([^/]+)\/transfers\/received$/.exec(url.pathname)
    const ruled = body.length ? await itinerary(mocks, request, url.pathname) : null
    const answer = (r) => (received ? receive(mocks, r, received[1]) : getResponse(handlers, r))
    const response = ruled?.response ?? (await answer(ruled?.request ?? request))
    if (!response) {
      return json(res, 404, { error: { code: 'not_found', message: 'not found', details: {} } })
    }
    if (url.pathname === '/auth/dev-login' && response.status === 204) {
      signInAs(String(JSON.parse(body.toString('utf8')).name).trim())
    }
    const out = {}
    response.headers.forEach((v, k) => {
      out[k] = v
    })
    let bytes = Buffer.from(await response.arrayBuffer())
    const type = out['content-type'] ?? ''
    if (type.startsWith('image/svg+xml')) {
      const png = svgToPng(bytes)
      if (png) {
        bytes = png
        out['content-type'] = 'image/png'
        delete out['content-length']
      }
    } else if (type.startsWith('application/json') && bytes.includes('"image/svg+xml"')) {
      bytes = Buffer.from(bytes.toString('utf8').replaceAll('"mime":"image/svg+xml"', '"mime":"image/png"'))
      delete out['content-length']
    }
    if (response.status === 200 && req.method === 'GET' && /^\/api\/v1\/books\/[^/]+\/(balances|tax-refunds)$/.test(url.pathname)) {
      bytes = Buffer.from(JSON.stringify(withRefundSummary(url, JSON.parse(bytes.toString('utf8')))))
      delete out['content-length']
    }
    if (response.status === 200 && ruled?.after) {
      bytes = Buffer.from(JSON.stringify(ruled.after(JSON.parse(bytes.toString('utf8')))))
      delete out['content-length']
    }
    if (response.status === 200 && url.pathname === '/api/v1/me/attention') {
      bytes = Buffer.from(JSON.stringify(withReceived(mocks, url, JSON.parse(bytes.toString('utf8')))))
      delete out['content-length']
    }
    if (recording && loseNext) {
      loseNext = false
      lostAnswers.set(req.headers['idempotency-key'], { status: response.status, out, bytes })
      return req.socket.destroy()
    }
    res.writeHead(response.status, out)
    res.end(bytes)
  } catch (err) {
    console.error('[mock]', err)
    json(res, 500, { error: { code: 'internal', message: 'internal', details: {} } })
  }
})

server.listen(port, host, () => {
  console.log(`mock backend on http://127.0.0.1:${port}`)
})
