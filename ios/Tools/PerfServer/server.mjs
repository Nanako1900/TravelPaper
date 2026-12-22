// 量性能用的假后端：站在 ios/Tools/MockServer 前面，把示例之旅放大。
//   node ios/Tools/PerfServer/server.mjs --port 5334 --mock http://127.0.0.1:5324 [--photos 40] [--items 15]
// - 图册的每张照片变成 40 张（15 → 600，翻页照契约），每张小图是一张 400×300 的 JPEG（24 种内容，地址各不相同）；
// - 每一天的日程项变成 15 倍（4 项 → 60 项），路段只留原来的。
// 其余的请求原样转给假后端。只读地看，不拿来测写入。
import { execFileSync } from 'node:child_process'
import { createServer } from 'node:http'
import { mkdtempSync, readFileSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { deflateSync } from 'node:zlib'

const arg = (name, fallback) => {
  const i = process.argv.indexOf(`--${name}`)
  return i > 0 ? process.argv[i + 1] : fallback
}
const port = Number(arg('port', '5334'))
const mock = arg('mock', 'http://127.0.0.1:5318')
const PHOTOS = Number(arg('photos', '40'))
const ITEMS = Number(arg('items', '15'))

/** 不加依赖画一张 JPEG：先写 PPM 一样的 PNG（zlib），再用 macOS 的 sips 转。 */
function picture(n) {
  const [w, h] = [400, 300]
  const raw = Buffer.alloc((w * 3 + 1) * h)
  for (let y = 0; y < h; y++) {
    for (let x = 0; x < w; x++) {
      const at = y * (w * 3 + 1) + 1 + x * 3
      const wave = Math.sin((x * (n + 3)) / 40) * 40 + Math.cos((y * (n + 5)) / 30) * 40 + ((x * 7 + y * 13) % 17)
      raw[at] = 90 + ((n * 37) % 120) + wave / 2
      raw[at + 1] = 90 + ((n * 61) % 120) + wave / 3
      raw[at + 2] = 90 + ((n * 83) % 120) - wave / 3
    }
  }
  const chunk = (type, data) => {
    const body = Buffer.concat([Buffer.from(type), data])
    const out = Buffer.alloc(body.length + 8)
    out.writeUInt32BE(data.length, 0)
    body.copy(out, 4)
    out.writeUInt32BE(crc(body), body.length + 4)
    return out
  }
  const head = Buffer.alloc(13)
  head.writeUInt32BE(w, 0)
  head.writeUInt32BE(h, 4)
  head.set([8, 2, 0, 0, 0], 8)
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk('IHDR', head),
    chunk('IDAT', deflateSync(raw)),
    chunk('IEND', Buffer.alloc(0)),
  ])
}

function crc(bytes) {
  let c = 0xffffffff
  for (const b of bytes) {
    c ^= b
    for (let k = 0; k < 8; k++) c = c & 1 ? (c >>> 1) ^ 0xedb88320 : c >>> 1
  }
  return (c ^ 0xffffffff) >>> 0
}

const scratch = mkdtempSync(join(tmpdir(), 'tp-perf-'))
const pictures = Array.from({ length: 24 }, (_, n) => {
  const png = join(scratch, `${n}.png`)
  const jpg = join(scratch, `${n}.jpg`)
  writeFileSync(png, picture(n))
  execFileSync('sips', ['-s', 'format', 'jpeg', '-s', 'formatOptions', '80', png, '--out', jpg], { stdio: 'ignore' })
  return readFileSync(jpg)
})

/** 第 k 份的编号：把 uuid 的第三段换成 7kkk，还是合法的编号，也能换回来。 */
const copyID = (id, k) => (k === 0 ? id : id.replace('-7000-', `-7${k.toString(16).padStart(3, '0')}-`))
const originalID = (id) => id.replace(/-7[0-9a-f]{3}-/, '-7000-')

async function upstream(path, req, body) {
  const headers = { ...req.headers }
  delete headers.host
  delete headers.connection
  delete headers['content-length']
  delete headers['accept-encoding']
  const method = req.method ?? 'GET'
  return fetch(mock + path, { method, headers, body: ['GET', 'HEAD'].includes(method) ? undefined : body, redirect: 'manual' })
}

/** 整本图册放大后的列表（按同样的筛选），每个筛选只算一次。 */
const lists = new Map()
async function photos(url, req) {
  const q = new URLSearchParams(url.searchParams)
  const [cursor, limit] = [q.get('cursor'), Number(q.get('limit') ?? 50)]
  q.delete('cursor')
  q.set('limit', '100')
  const path = `${url.pathname}?${q}`
  if (!lists.has(path)) {
    const page = await (await upstream(path, req)).json()
    const ready = (q.get('state') ?? 'ready') === 'ready' && q.get('deleted') !== 'true'
    lists.set(path, page.items.flatMap((p) => Array.from({ length: ready ? PHOTOS : 1 }, (_, k) => ({ ...p, id: copyID(p.id, k) }))))
  }
  const all = lists.get(path)
  const start = cursor ? all.findIndex((p) => p.id === cursor) + 1 : 0
  const items = all.slice(start, start + limit)
  return { items, next_cursor: start + limit < all.length ? items.at(-1).id : null }
}

const times = (list) => list.map((x) => ({ ...x, count: x.count * PHOTOS }))

createServer(async (req, res) => {
  try {
    const chunks = []
    for await (const c of req) chunks.push(c)
    const url = new URL(req.url, mock)
    const json = (v) => {
      res.writeHead(200, { 'content-type': 'application/json' })
      res.end(JSON.stringify(v))
    }
    if (url.pathname === '/__mock/reset') lists.clear()
    if (req.method === 'GET') {
      if (/\/album\/photos$/.test(url.pathname)) return json(await photos(url, req))
      if (/\/album\/photos\/[^/]+\/(thumb|preview)$/.test(url.pathname)) {
        const id = url.pathname.split('/').at(-2)
        const n = [...id].reduce((s, c) => (s * 31 + c.charCodeAt(0)) >>> 0, 7) % pictures.length
        res.writeHead(200, { 'content-type': 'image/jpeg', 'cache-control': 'private, max-age=31536000, immutable' })
        return res.end(pictures[n])
      }
      if (/\/album$/.test(url.pathname)) {
        const s = await (await upstream(req.url, req)).json()
        if (!s.by_date) return json(s)
        return json({ ...s, total: s.total * PHOTOS, unsorted: s.unsorted * PHOTOS, by_date: times(s.by_date),
          by_item: times(s.by_item), by_member: times(s.by_member) })
      }
      if (/\/days\/\d{4}-\d{2}-\d{2}$/.test(url.pathname)) {
        const d = await (await upstream(req.url, req)).json()
        if (!d.items) return json(d)
        const items = d.items.flatMap((item) => Array.from({ length: ITEMS }, (_, k) => ({ ...item, id: copyID(item.id, k) })))
        return json({ ...d, day: { ...d.day, item_count: items.length }, items })
      }
    }
    const answer = await upstream(req.url.replace(/-7[0-9a-f]{3}-/g, (m) => originalID(m)), req, Buffer.concat(chunks))
    const headers = Object.fromEntries([...answer.headers].filter(([k]) => !['content-length', 'transfer-encoding',
      'content-encoding', 'set-cookie', 'connection'].includes(k)))
    const cookies = answer.headers.getSetCookie()
    if (cookies.length) headers['set-cookie'] = cookies
    res.writeHead(answer.status, headers)
    res.end(Buffer.from(await answer.arrayBuffer()))
  } catch (error) {
    res.writeHead(502, { 'content-type': 'application/json' })
    res.end(JSON.stringify({ error: { code: 'perf_server', message: String(error) } }))
  }
}).listen(port, '127.0.0.1', () => console.log(`perf server on http://127.0.0.1:${port} -> ${mock}`))
