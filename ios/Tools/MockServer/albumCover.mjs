// 「放进阅读页」（契约 useAlbumPhoto）：网页的假数据还没有这个接口，照契约和后端（backend/internal/attachments/album.go）补上。
// 用大图预览另做一张自己拍的配图，再设成目标的主图，两步在同一组改动里，撤回时一起撤。网页自己有了以后，这里删掉。

const answered = new WeakMap() // 这一份假数据 -> 幂等键 -> 回答

const headers = (request, more) => {
  const h = new Headers({ 'X-TP-CSRF': request.headers.get('X-TP-CSRF') ?? '', ...more })
  const cookie = request.headers.get('cookie')
  if (cookie) h.set('cookie', cookie)
  return h
}

/** 不是这个接口时返回 null。`send`：交给网页的假后端；`toPng`：把示例的 SVG 画成 PNG（配图只收位图）。 */
export async function albumCover(m, request, path, send, toPng) {
  const [, bookId, id] = /^\/api\/v1\/books\/([^/]+)\/album\/photos\/([^/]+)\/use-as-cover$/.exec(path) ?? []
  if (!id || request.method !== 'POST') return null
  const keys = answered.get(m) ?? answered.set(m, new Map()).get(m)
  const key = request.headers.get('Idempotency-Key')
  if (key && keys.has(key)) return keys.get(key).clone()
  const response = await place(m, request, bookId, id, send, toPng)
  if (key && response.status === 201) keys.set(key, response.clone())
  return response
}

async function place(m, request, bookId, id, send, toPng) {
  const base = `${new URL(request.url).origin}/api/v1/books/${bookId}`
  const { target } = await request.json()
  const photo = m.db.albumPhotos.find((p) => p.id === id && p.book_id === bookId && p.state === 'ready')
  const book = m.db.books.find((b) => b.id === bookId)
  if (!photo || !book) return m.apiError('not_found')
  if (book.archived) return m.apiError('book_archived')
  if (photo.preview !== 'ready') return m.apiError('preview_not_ready')
  const at = `${base}/${target.type === 'day' ? 'days' : 'items'}/${target.id}`
  const read = await send(new Request(at, { headers: headers(request) }))
  if (read.status !== 200) return read
  const body = await read.json()
  const current = target.type === 'day' ? body.day : body
  if (current.candidates) return m.apiError('invalid_request', { fields: ['target'] })
  if (request.headers.get('If-Match') !== `"${current.version}"`) return m.apiError('version_conflict', { current })

  const preview = await send(new Request(`${base}/album/photos/${id}/preview`, { headers: headers(request) }))
  const bytes = Buffer.from(await preview.arrayBuffer())
  const png = (preview.headers.get('content-type') ?? '').startsWith('image/svg') ? toPng(bytes) : bytes
  const by = m.db.members.find((x) => x.id === photo.uploaded_by_member_id)?.name ?? ''
  const form = new FormData()
  form.set('target', new Blob([JSON.stringify(target)], { type: 'application/json' }))
  form.set('photo', new Blob([JSON.stringify({ origin: 'own', source_name: by, source_url: null })], { type: 'application/json' }))
  form.set('file', new File([png], 'cover.png', { type: 'image/png' }))
  const added = await send(new Request(`${base}/photos`, { method: 'POST', headers: headers(request), body: form }))
  if (added.status !== 201) return added
  const made = await added.json()
  const changeSet = added.headers.get('X-Change-Set')
  const chosen = await send(
    new Request(at, {
      method: 'PATCH',
      headers: headers(request, {
        'If-Match': `"${current.version}"`,
        'X-Change-Set': changeSet,
        'Content-Type': 'application/merge-patch+json',
      }),
      body: JSON.stringify({ [target.type === 'day' ? 'photo_id' : 'cover_photo_id']: made.id }),
    }),
  )
  if (chosen.status !== 200) return chosen
  return new Response(JSON.stringify({ id: made.id, version: made.version, origin: 'own', source_name: by }), {
    status: 201,
    headers: { 'Content-Type': 'application/json', 'X-Change-Set': changeSet },
  })
}
