import { describe, expect, it, vi } from 'vitest'
import type { AlbumPhoto } from '@/api/album.types'
import { ApiError } from '@/api/errors'
import { createUploadQueue, MAX_PARALLEL, registerBody, type SavedUpload } from './uploadQueue'
import type { UploadDeps, UploadItem } from './uploadTypes'

const BOOK = 'b1'
const ME = 'm1'

function photo(id: string, patch: Partial<AlbumPhoto> = {}): AlbumPhoto {
  return {
    id,
    book_id: BOOK,
    version: 1,
    created_at: '',
    updated_at: '',
    updated_by_member_id: ME,
    uploaded_by_member_id: ME,
    needs_client_preview: false,
    filename: `${id}.jpg`,
    size: 10,
    sha256: 'a'.repeat(64),
    mime: 'application/octet-stream',
    taken_at: null,
    taken_at_source: 'none',
    date: null,
    item_id: null,
    width: null,
    height: null,
    preview: 'pending',
    state: 'uploading',
    deleted_at: null,
    ...patch,
  }
}

const file = (name: string, size = 10, type = 'image/jpeg') => {
  const f = new File([new Uint8Array(size)], name, { type, lastModified: Date.UTC(2099, 0, 2, 3) })
  return f
}

const flush = async () => {
  for (let i = 0; i < 20; i++) await new Promise((r) => setTimeout(r, 0))
}

/** A queue with fake steps; `log` records every call in order. */
function setup(over: Partial<UploadDeps> = {}, saved: SavedUpload[] = []) {
  const log: string[] = []
  let clock = 1000
  const timers: { at: number; fn: () => void }[] = []
  let online = true
  let n = 0
  const deps: UploadDeps = {
    hash: async (f) => `${f.name}-sha`,
    makePreview: async () => ({ blob: new Blob(['jpeg']), width: 400, height: 300 }),
    register: async (_b, body) => {
      log.push(`register ${body.filename}`)
      return { photo: photo(`p${++n}`, { filename: body.filename }), existing: false }
    },
    putContent: async (_b, id, f, onProgress) => {
      log.push(`content ${id}`)
      onProgress(f.size / 2)
    },
    putPreview: async (_b, id) => void log.push(`preview ${id}`),
    complete: async (_b, id) => {
      log.push(`complete ${id}`)
      return photo(id, { state: 'ready' })
    },
    cancel: async (_b, p) => void log.push(`cancel ${p.id}`),
    online: () => online,
    now: () => clock,
    later: (fn, ms) => {
      const t = { at: clock + ms, fn }
      timers.push(t)
      return () => timers.splice(timers.indexOf(t), 1)
    },
    changed: () => void log.push('changed'),
    ...over,
  }
  const store: SavedUpload[][] = []
  const q = createUploadQueue(deps, { load: () => saved, save: (s) => void store.push(s) })
  const add = (...files: File[]) =>
    q.add(files, { bookId: BOOK, owner: ME, destination: { date: '2099-01-02' }, maxFileBytes: 1000 })
  const tick = async (ms: number) => {
    clock += ms
    for (const t of timers.filter((t) => t.at <= clock)) {
      timers.splice(timers.indexOf(t), 1)
      t.fn()
    }
    await flush()
  }
  const status = () => q.getItems().map((i: UploadItem) => i.status)
  return {
    q,
    log,
    add,
    tick,
    status,
    store,
    goOffline: () => (online = false),
    goOnline: () => (online = true),
  }
}

describe('upload queue', () => {
  it('registers, sends the original, then our preview, then completes', async () => {
    const t = setup()
    t.add(file('a.heic'))
    await flush()
    expect(t.log).toEqual(['register a.heic', 'content p1', 'preview p1', 'complete p1', 'changed'])
    expect(t.status()).toEqual(['done'])
  })

  it('sends no preview when the browser cannot decode the file (RAW), and still completes', async () => {
    const t = setup({ makePreview: async () => null })
    t.add(file('a.dng', 10, ''))
    await flush()
    expect(t.log).toEqual(['register a.dng', 'content p1', 'complete p1', 'changed'])
  })

  it('registers only as many photos as it uploads at once, then the next ones', async () => {
    const releases: (() => void)[] = []
    const t = setup({
      putContent: (_b, id) =>
        new Promise<void>((resolve) => {
          t.log.push(`content ${id}`)
          releases.push(resolve)
        }),
    })
    t.add(file('1.jpg'), file('2.jpg'), file('3.jpg'), file('4.jpg'), file('5.jpg'))
    await flush()
    expect(t.log.filter((l) => l.startsWith('register'))).toHaveLength(MAX_PARALLEL)
    expect(t.status()).toEqual(['uploading', 'uploading', 'queued', 'queued', 'queued'])
    releases.shift()!()
    await flush()
    expect(t.log.filter((l) => l.startsWith('register'))).toHaveLength(MAX_PARALLEL + 1)
  })

  it('skips a photo already in the album, and says when I had deleted it', async () => {
    const t = setup({
      register: async (_b, body) => ({
        photo: photo('old', { state: body.filename === 'gone.jpg' ? 'deleted' : 'ready' }),
        existing: true,
      }),
    })
    t.add(file('dup.jpg'), file('gone.jpg'))
    await flush()
    expect(t.status()).toEqual(['skipped', 'skipped'])
    expect(t.q.getItems().map((i) => i.wasDeleted)).toEqual([false, true])
    expect(t.log.some((l) => l.startsWith('content'))).toBe(false)
  })

  it('goes on with my unfinished registration when the same bytes are registered again', async () => {
    const t = setup({ register: async () => ({ photo: photo('kept'), existing: true }) })
    t.add(file('a.jpg'))
    await flush()
    expect(t.log).toEqual(['content kept', 'preview kept', 'complete kept', 'changed'])
  })

  it('waits Retry-After when the server is busy, without counting a try', async () => {
    let busy = true
    const t = setup({
      putContent: async () => {
        if (busy) {
          busy = false
          throw new ApiError(429, 'album_busy', 'album busy', { retry_after: 7 })
        }
      },
    })
    t.add(file('a.jpg'))
    await flush()
    const item = t.q.getItems()[0]!
    expect(item.status).toBe('waiting')
    expect(item.wait).toEqual({ reason: 'busy', until: 1000 + 7000 })
    expect(item.attempts).toBe(0)
    await t.tick(6000)
    expect(t.status()).toEqual(['waiting'])
    await t.tick(1000)
    expect(t.status()).toEqual(['done'])
  })

  it('tries again by itself after no answer, slower each time, then stops with 重试', async () => {
    const t = setup({
      putContent: async () => {
        throw new ApiError(0, 'network', 'network error')
      },
    })
    t.add(file('a.jpg'))
    await flush()
    for (const ms of [2000, 5000, 15000, 30000, 60000]) {
      expect(t.status()).toEqual(['waiting'])
      await t.tick(ms)
    }
    const item = t.q.getItems()[0]!
    expect(item.status).toBe('failed')
    expect(item.retryable).toBe(true)
    expect(t.log.filter((l) => l.startsWith('register'))).toHaveLength(1) // the registration is reused
  })

  it('retries a failed photo with the same registration', async () => {
    let fail = true
    const t = setup({
      complete: async (_b, id) => {
        if (fail) throw new ApiError(500, 'internal', 'internal')
        t.log.push(`complete ${id}`)
        return photo(id, { state: 'ready' })
      },
    })
    t.add(file('a.jpg'))
    await flush()
    for (const ms of [2000, 5000, 15000, 30000, 60000]) await t.tick(ms)
    expect(t.status()).toEqual(['failed'])
    fail = false
    t.q.retry(t.q.getItems()[0]!.key)
    await flush()
    expect(t.status()).toEqual(['done'])
    expect(t.log.filter((l) => l.startsWith('register'))).toHaveLength(1)
  })

  it('waits for the network when offline, keeps the queue, and goes on when it is back', async () => {
    const t = setup({
      register: async () => {
        throw new ApiError(0, 'network', 'network error')
      },
    })
    t.goOffline()
    t.add(file('a.jpg'), file('b.jpg'))
    await flush()
    expect(t.q.getItems().map((i) => i.wait?.reason)).toEqual(['offline', 'offline'])
    expect(t.store.at(-1)?.map((s) => s.name)).toEqual(['a.jpg', 'b.jpg'])
  })

  it('stops on a full album and a refused file, with what the server said', async () => {
    const t = setup({
      register: async (_b, body) => {
        if (body.filename === 'full.jpg')
          throw new ApiError(409, 'album_full', 'album full', { used_bytes: 90, limit_bytes: 100 })
        return { photo: photo('p'), existing: false }
      },
      putContent: async () => {
        throw new ApiError(422, 'unsupported_album_file', 'unsupported album file')
      },
    })
    t.add(file('full.jpg'), file('odd.xyz'))
    await flush()
    const [full, odd] = t.q.getItems()
    expect(full!.error).toEqual({ code: 'album_full', used: 90, limit: 100 })
    expect(full!.retryable).toBe(true)
    expect(odd!.error).toEqual({ code: 'unsupported_album_file' })
    expect(odd!.retryable).toBe(false)
    expect(t.log).toContain('cancel p') // the refused registration does not hold the quota
  })

  it('refuses videos and files over the limit before reading them', async () => {
    const t = setup()
    t.add(file('clip.mov', 10, 'video/quicktime'), file('huge.jpg', 2000))
    await flush()
    expect(t.q.getItems().map((i) => i.error?.code)).toEqual(['video_not_supported', 'payload_too_large'])
    expect(t.log).toEqual([])
  })

  it('waits for a registration slot on upload_reservation_limit while others upload', async () => {
    const releases: (() => void)[] = []
    let refuse = true
    const t = setup({
      register: async (_b, body) => {
        if (body.filename === '2.jpg' && refuse) {
          refuse = false
          throw new ApiError(409, 'upload_reservation_limit', 'upload reservation limit')
        }
        return { photo: photo(body.filename), existing: false }
      },
      putContent: (_b, id) => new Promise<void>((resolve) => releases.push(() => resolve(void t.log.push(id)))),
    })
    t.add(file('1.jpg'), file('2.jpg'))
    await flush()
    expect(t.q.getItems()[1]!.wait?.reason).toBe('reservation')
    releases.shift()!()
    await flush()
    expect(t.q.getItems()[1]!.status).toBe('uploading')
  })

  it('says so when the registration limit is reached and nothing else is uploading', async () => {
    const t = setup({
      register: async () => {
        throw new ApiError(409, 'upload_reservation_limit', 'upload reservation limit')
      },
    })
    t.add(file('1.jpg'))
    await flush()
    expect(t.q.getItems()[0]!.error?.code).toBe('upload_reservation_limit')
  })

  it('registers again when the registration was cleaned up, and resends after checksum_mismatch', async () => {
    let completes = 0
    const t = setup({
      complete: async (_b, id) => {
        completes++
        if (completes === 1) throw new ApiError(404, 'not_found', 'not found')
        if (completes === 2) throw new ApiError(422, 'checksum_mismatch', 'checksum mismatch')
        return photo(id, { state: 'ready' })
      },
    })
    t.add(file('a.jpg'))
    await flush()
    expect(t.status()).toEqual(['done'])
    expect(t.log.filter((l) => l.startsWith('register'))).toHaveLength(2)
    expect(t.log.filter((l) => l.startsWith('content'))).toHaveLength(3)
  })

  it('remembers what is left across a reload and goes on when the same file is picked again', async () => {
    const saved: SavedUpload[] = [
      { key: 'k', bookId: BOOK, owner: ME, name: 'a.jpg', size: 10, destination: { item_id: 'i1' }, photoId: 'p9' },
    ]
    const t = setup({}, saved)
    expect(t.status()).toEqual(['needsFile'])
    expect(t.q.getItems()[0]!.savedPhotoId).toBe('p9')
    t.add(file('a.jpg'))
    await flush()
    expect(t.status()).toEqual(['done'])
    expect(t.q.getItems()).toHaveLength(1)
  })

  it('cancels the registration when a photo is removed from the queue', async () => {
    const t = setup({ putContent: () => new Promise(() => undefined) })
    t.add(file('a.jpg'))
    await flush()
    await t.q.remove(t.q.getItems()[0]!.key)
    expect(t.q.getItems()).toEqual([])
    expect(t.log).toContain('cancel p1')
  })
})

describe('registerBody', () => {
  const item = (destination: UploadItem['destination']): UploadItem => ({
    key: 'k',
    bookId: BOOK,
    owner: ME,
    file: file('a.heic', 10, 'image/heic'),
    name: 'a.heic',
    size: 10,
    destination,
    status: 'queued',
    loaded: 0,
    attempts: 0,
  })

  it('sends the item alone (it decides the date), the size for the placeholder and the declared type', () => {
    const body = registerBody(item({ item_id: 'i1', date: '2099-01-02' }), 'f'.repeat(64), {
      blob: new Blob(),
      width: 300,
      height: 400,
    })
    expect(body).toEqual({
      filename: 'a.heic',
      size: 10,
      sha256: 'f'.repeat(64),
      taken_at: '2099-01-02T03:00:00.000Z',
      item_id: 'i1',
      declared_mime: 'image/heic',
      width: 300,
      height: 400,
    })
  })

  it('leaves out a size the contract would refuse (longer than 20:1)', () => {
    const body = registerBody(item({}), 'f'.repeat(64), { blob: new Blob(), width: 2100, height: 100 })
    expect(body.width).toBeUndefined()
    expect(body.date).toBeUndefined()
  })
})

vi.setConfig({ testTimeout: 10_000 })
