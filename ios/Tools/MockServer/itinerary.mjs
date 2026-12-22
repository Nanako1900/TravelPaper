// 日程和旅行日期里网页的假数据还没有的规矩，照契约和后端补上（docs/contract/api.md「行程」、backend/internal/{itinerary,books}）：
// - 改一项：`stay`、`transport`、`estimate` 是合并，不是整个换掉；住宿的入住日就是日程的日期，退房日晚于它、在旅行里
// - 挪一项：住宿和备选的住宿等距跟着挪，退房日出了旅行就整个拒绝
// - 改旅行日期：有内容落在新的日期之外就整个拒绝，只说 `date_outside_book`
// 只在这几处改写请求或者先拒绝，其余仍由网页的假后端回答；不另编字段和错误码。网页自己有了以后，这里删掉。

const DAY = 86_400_000
const shift = (date, days) => new Date(Date.parse(`${date}T00:00:00Z`) + days * DAY).toISOString().slice(0, 10)
const nights = (stay) => (Date.parse(stay.check_out_date) - Date.parse(stay.check_in_date)) / DAY
const same = (a, b) => JSON.stringify(a) === JSON.stringify(b)

/** RFC 7396：对象合并，null 清掉。 */
function merge(old, patch) {
  if (patch === null || typeof patch !== 'object' || Array.isArray(patch)) return patch
  const base = old && typeof old === 'object' ? old : {}
  return { ...base, ...Object.fromEntries(Object.entries(patch).map(([k, v]) => [k, merge(base[k], v)])) }
}

const versionSeen = (request, thing) => request.headers.get('If-Match') === `"${thing.version}"`

function again(request, body) {
  return new Request(request.url, { method: request.method, headers: request.headers, body: JSON.stringify(body) })
}

/** 处理得了的（要拒绝，或者要改写请求）返回 `{ response }` 或 `{ request, after }`，别的返回 null。 */
export async function itinerary(m, request, path) {
  const [, bookId, rest = ''] = /^\/api\/v1\/books\/([^/]+)(?:\/(.*))?$/.exec(path) ?? []
  const book = m.db.books.find((b) => b.id === bookId)
  if (!book) return null
  if (request.method === 'PATCH' && rest === '') return bookDates(m, request, book)
  const [, itemId, move] = /^items\/([^/]+)(\/move)?$/.exec(rest) ?? []
  const item = m.db.items.find((i) => i.id === itemId && i.book_id === bookId)
  if (!item || !versionSeen(request, item)) return null
  if (request.method === 'PATCH' && !move) return patchItem(m, request, book, item)
  if (request.method === 'POST' && move) return moveItem(m, request, book, item)
  return null
}

const refuse = (m, rule) => ({ response: m.apiError('rule_violation', { rule }) })

async function patchItem(m, request, book, item) {
  const patch = await request.clone().json()
  const body = { ...patch }
  for (const key of ['stay', 'transport', 'estimate']) if (key in patch) body[key] = merge(item[key], patch[key])
  const stay = body.stay === undefined ? item.stay : body.stay
  if (stay && (body.type ?? item.type) === 'stay') {
    if (stay.check_in_date !== item.date || !(stay.check_out_date > stay.check_in_date)) return refuse(m, 'invalid_date_range')
    if (stay.check_out_date > book.end_date) return refuse(m, 'date_outside_book')
  }
  return { request: again(request, body) }
}

async function moveItem(m, request, book, item) {
  const { date } = await request.clone().json()
  if (date < book.start_date || date > book.end_date) return refuse(m, 'date_outside_book')
  const moved = (stay) => (stay ? { ...stay, check_in_date: date, check_out_date: shift(date, nights(stay)) } : stay)
  const stays = [item.stay, ...(item.candidates ?? []).map((c) => c.stay)].filter(Boolean)
  if (stays.some((s) => moved(s).check_out_date > book.end_date)) return refuse(m, 'date_outside_book')
  const next = { stay: moved(item.stay) }
  if (item.candidates) next.candidates = item.candidates.map((c) => ({ ...c, stay: moved(c.stay) }))
  // 网页的假后端只挪日期和次序，写完再把住宿补上，这一项和那组改动里记的都换。
  return {
    request,
    after: (made) => {
      const now = m.db.items.find((i) => i.id === item.id)
      if (!now || now.version !== made.version || same(now.stay, next.stay)) return made
      Object.assign(now, next)
      return { ...made, ...next }
    },
  }
}

async function bookDates(m, request, book) {
  if (!versionSeen(request, book)) return null
  const body = await request.clone().json()
  const start = body.start_date ?? book.start_date
  const end = body.end_date ?? book.end_date
  if (start === book.start_date && end === book.end_date) return null
  if (end < start) return refuse(m, 'invalid_date_range')
  const out = (date) => Boolean(date) && (date < start || date > end)
  const mine = (rows) => rows.filter((r) => r.book_id === book.id)
  const { db } = m
  const stays = mine(db.items).flatMap((i) => [i.stay, ...(i.candidates ?? []).map((c) => c.stay)])
  const days = [...db.dayMeta].filter(([key, d]) => key.startsWith(book.id) && (d.city || d.title || d.photo_id))
  const dates = [
    ...mine(db.items).map((i) => i.date),
    ...stays.filter(Boolean).flatMap((s) => [s.check_in_date, s.check_out_date]),
    ...mine(db.legs).map((l) => l.date),
    ...mine(db.journals).map((j) => j.date),
    ...mine(db.pages).map((p) => p.pinned_date),
    ...mine(db.attachments).filter((a) => a.target?.type === 'day').map((a) => a.target.id),
    ...days.map(([key]) => key.slice(-10)),
  ]
  return dates.some(out) ? refuse(m, 'date_outside_book') : null
}

/** 界面测试用：行程还空着，AI 填好的几项在等确认。原来等确认的几处改动换成「加上这几项」。 */
export function emptyTrip(m, waiting = 'both') {
  const { db } = m
  const { bookId, members } = m.SAMPLE
  const items = db.items.filter((i) => i.book_id === bookId)
  for (const cs of db.changeSets.filter((c) => c.book_id === bookId && c.status === 'held')) {
    if (waiting === 'theirs' && cs.actor.member_id === members.me) cs.status = 'discarded'
    const ids = (db.held.get(cs.id) ?? []).map((op) => op.id)
    const added = items.filter((i) => ids.includes(i.id))
    db.held.set(cs.id, added.map((i) => ({ collection: 'items', id: i.id, action: 'create', before: null, after: { ...i } })))
    cs.op_count = added.length
    cs.summary = '填好了最后一天的安排'
  }
  db.items = db.items.filter((i) => i.book_id !== bookId)
  db.legs = db.legs.filter((l) => l.book_id !== bookId)
}

/** 界面测试用：等确认的都已经在别处处理掉了（那个人在电脑上丢弃了，或者 AI 撤回了）。 */
export function settleHeld(m) {
  for (const cs of m.db.changeSets) if (cs.status === 'held') cs.status = 'discarded'
}
