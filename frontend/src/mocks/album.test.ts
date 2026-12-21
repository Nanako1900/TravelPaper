import { describe, expect, it } from 'vitest'
import { sha256Hex } from './album'
import { db } from './db'
import { SAMPLE } from './fixtures/sampleTrip'

const base = `http://localhost/api/v1/books/${SAMPLE.bookId}/album`
const headers = { 'Content-Type': 'application/json', 'X-TP-CSRF': SAMPLE.csrfToken }
const bytes: Uint8Array<ArrayBuffer> = new Uint8Array([0xff, 0xd8, 0xff, 0xe0, 9, 9, 9])

async function register(body: Record<string, unknown>) {
  return fetch(`${base}/photos`, { method: 'POST', headers, body: JSON.stringify(body) })
}

describe('mock 图册 behaves like the contract', () => {
  it('registers (201), returns the same registration for the same bytes (200), checks the bytes, completes', async () => {
    const sha = await sha256Hex(bytes)
    const first = await register({ filename: 'x.jpg', size: bytes.length, sha256: sha })
    expect(first.status).toBe(201)
    const photo = (await first.json()) as { id: string; state: string }
    expect(photo.state).toBe('uploading')
    expect((await register({ filename: 'y.jpg', size: bytes.length, sha256: sha })).status).toBe(200)
    const put = (body: Uint8Array<ArrayBuffer>) =>
      fetch(`${base}/photos/${photo.id}/content`, { method: 'PUT', headers: { 'X-TP-CSRF': SAMPLE.csrfToken }, body })
    expect((await put(new Uint8Array([1, 2, 3, 4, 5, 6, 7]))).status).toBe(422)
    expect((await fetch(`${base}/photos/${photo.id}/complete`, { method: 'POST', headers })).status).toBe(422)
    expect((await put(bytes)).status).toBe(204)
    const done = await fetch(`${base}/photos/${photo.id}/complete`, { method: 'POST', headers })
    expect(await done.json()).toMatchObject({ state: 'ready', mime: 'image/jpeg', preview: 'ready' })
  })

  it('refuses videos, files over the limit, and a 51st unfinished registration', async () => {
    const sha = (n: number) => n.toString(16).padStart(64, '0')
    expect((await register({ filename: 'a.mov', size: 5, sha256: sha(1) })).status).toBe(422)
    const big = await register({ filename: 'a.jpg', size: 200_000_000, sha256: sha(2) })
    expect(big.status).toBe(413)
    expect(await big.json()).toMatchObject({ error: { code: 'payload_too_large', details: { size: 200_000_000 } } })
    // One is left over from the fixture; 49 more make 50.
    for (let i = 0; i < 49; i++)
      expect((await register({ filename: `${i}.jpg`, size: 5, sha256: sha(100 + i) })).status).toBe(201)
    const over = await register({ filename: 'last.jpg', size: 5, sha256: sha(999) })
    expect(await over.json()).toMatchObject({ error: { code: 'upload_reservation_limit' } })
  })

  it('uses a download ticket once; a HEAD does not use it up', async () => {
    const id = db.albumPhotos.find((p) => p.state === 'ready')!.id
    const t = await fetch(`${base}/downloads`, { method: 'POST', headers, body: JSON.stringify({ ids: [id] }) })
    const { selection } = (await t.json()) as { selection: string }
    const url = `${base}/download?selection=${selection}`
    expect((await fetch(url, { method: 'HEAD' })).status).toBe(200)
    expect((await fetch(url)).status).toBe(200)
    expect((await fetch(url)).status).toBe(404)
    expect((await fetch(`${url}&date=2099-01-01`)).status).toBe(400)
  })

  it('lets only the uploader delete, and keeps someone else’s unfinished registrations out of sight', async () => {
    const his = db.albumPhotos.find((p) => p.uploaded_by_member_id === SAMPLE.members.he && p.state === 'ready')!
    const del = await fetch(`${base}/photos/delete`, {
      method: 'POST',
      headers,
      body: JSON.stringify({ photos: [{ id: his.id, version: his.version }] }),
    })
    expect(del.status).toBe(404)
    const list = (await (await fetch(`${base}/photos?state=uploading`)).json()) as {
      items: { uploaded_by_member_id: string }[]
    }
    expect(list.items.every((p) => p.uploaded_by_member_id === SAMPLE.members.me)).toBe(true)
  })
})
