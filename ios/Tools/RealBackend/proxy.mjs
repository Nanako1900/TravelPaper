// 真后端前面的一个小代理（scripts/real-backend.sh 用）：平常原样转发；测试可以让它「把请求送到、答案丢掉」，
// 或者「根本没送到」，用来走一遍「回答丢了再重试」。只监听 127.0.0.1，不记请求头和内容。
//
//   node proxy.mjs --port 5399 --target http://127.0.0.1:5398
//
//   POST   /__proxy/rules  {"method":"POST","path":"/expenses$","mode":"lose"|"refuse","times":1}
//   DELETE /__proxy        清掉规则和记录
//   GET    /__proxy/log    [{method, path, status, mode}]（不含查询参数）
import http from 'node:http'

const arg = (name) => process.argv[process.argv.indexOf(`--${name}`) + 1]
const port = Number(arg('port'))
const target = new URL(arg('target'))
const agent = new http.Agent({ keepAlive: true })
let rules = []
let log = []

const read = async (stream) => {
  const parts = []
  for await (const p of stream) parts.push(p)
  return Buffer.concat(parts)
}

async function control(req, res) {
  const path = req.url.slice('/__proxy'.length)
  if (req.method === 'DELETE') {
    rules = []
    log = []
  } else if (path === '/rules') {
    const rule = JSON.parse((await read(req)).toString())
    rules.push({ ...rule, path: new RegExp(rule.path), left: rule.times ?? 1 })
  }
  res.writeHead(200, { 'Content-Type': 'application/json' })
  res.end(JSON.stringify(path === '/log' ? log : {}))
}

function take(method, path) {
  const rule = rules.find((r) => r.left > 0 && r.method === method && r.path.test(path))
  if (rule) rule.left -= 1
  return rule?.mode
}

const server = http.createServer(async (req, res) => {
  if (req.url.startsWith('/__proxy')) return control(req, res)
  const path = req.url.split('?')[0]
  const mode = take(req.method, path)
  const entry = { method: req.method, path, status: 0, mode: mode ?? 'pass' }
  log.push(entry)
  try {
    // 先收完整个请求：丢掉答案时，服务端一定已经收全了。
    const body = await read(req)
    if (mode === 'refuse') return req.socket.destroy()
    const answer = await new Promise((resolve, reject) => {
      const up = http.request({
        host: target.hostname, port: target.port, method: req.method, path: req.url, agent, headers: req.headers,
      }, resolve)
      up.on('error', reject)
      up.end(body)
    })
    entry.status = answer.statusCode
    if (mode === 'lose') {
      await read(answer)
      return req.socket.destroy()
    }
    res.writeHead(answer.statusCode, answer.rawHeaders)
    answer.pipe(res)
  } catch {
    req.socket.destroy()
  }
})
server.listen(port, '127.0.0.1', () => console.log(`proxy 127.0.0.1:${port}`))
