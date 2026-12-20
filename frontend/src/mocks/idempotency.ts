import { db } from './db'
import { apiError } from './http'

/**
 * `Idempotency-Key` on POST, as the backend does it (api.md 幂等): the same
 * key with the same request returns the first answer again (status, body and
 * `X-Change-Set`); the same key with another request is 422
 * `idempotency_key_reused`. Only successful answers are remembered, like the
 * backend's replay memo, which is written with the change it records.
 * Kept per mock database, so `resetDb` forgets them too.
 */
interface Memo {
  fingerprint: string
  status: number
  body: string
  headers: [string, string][]
}

const memos = new WeakMap<object, Map<string, Memo>>()

function memosNow(): Map<string, Memo> {
  let m = memos.get(db)
  if (!m) memos.set(db, (m = new Map()))
  return m
}

/** What the request asks for: its address, the change set it joins and its body (a form by its parts). */
async function fingerprintOf(request: Request): Promise<string> {
  const head = `${request.method} ${new URL(request.url).pathname} ${request.headers.get('X-Change-Set') ?? ''}`
  const type = request.headers.get('Content-Type') ?? ''
  if (!type.startsWith('multipart/form-data')) return `${head}\n${await request.clone().text()}`
  const form = await request.clone().formData()
  const parts: string[] = []
  for (const [name, value] of form.entries()) {
    parts.push(
      typeof value === 'string' ? `${name}=${value}` : `${name}:${value.name}:${value.size}:${await value.text()}`,
    )
  }
  return `${head}\n${parts.join('\n')}`
}

/** Run `handle` once per key; repeat its answer for the same request with the same key. */
export async function idempotent(request: Request, handle: () => Promise<Response> | Response): Promise<Response> {
  const key = request.headers.get('Idempotency-Key')
  if (!key) return handle()
  const fingerprint = await fingerprintOf(request)
  const memo = memosNow().get(key)
  if (memo) {
    if (memo.fingerprint !== fingerprint) return apiError('rule_violation', { rule: 'idempotency_key_reused' })
    return new Response(memo.body, { status: memo.status, headers: memo.headers })
  }
  const res = await handle()
  if (res.ok) {
    memosNow().set(key, {
      fingerprint,
      status: res.status,
      body: await res.clone().text(),
      headers: [...res.headers.entries()],
    })
  }
  return res
}
