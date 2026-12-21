import type { AlbumDestination, AlbumRegister } from '@/api/album.types'
import { classify, type Outcome, type Step } from './uploadErrors'
import type { PreparedPreview, UploadDeps, UploadItem } from './uploadTypes'

/** The contract allows two parallel PUTs per account (api.md 429 upload_in_progress). */
export const MAX_PARALLEL = 2

/** What survives a reload (never the bytes): enough to show what is left and match a re-picked file. */
export interface SavedUpload {
  key: string
  bookId: string
  owner: string
  name: string
  size: number
  destination: AlbumDestination
  sha256?: string
  photoId?: string
}

export interface UploadStorage {
  load: () => SavedUpload[]
  save: (items: SavedUpload[]) => void
}

const FINISHED = new Set(['done', 'skipped'])
const ACTIVE = new Set(['preparing', 'registering', 'uploading', 'finishing'])

export function isActive(item: UploadItem): boolean {
  return ACTIVE.has(item.status)
}

export function isFinished(item: UploadItem): boolean {
  return FINISHED.has(item.status)
}

/** The registration body: an item decides the date; nothing = by when it was taken. */
export function registerBody(item: UploadItem, sha256: string, preview: PreparedPreview | null): AlbumRegister {
  const body: AlbumRegister = { filename: item.name, size: item.size, sha256 }
  const file = item.file
  if (file && Number.isFinite(file.lastModified) && file.lastModified > 0)
    body.taken_at = new Date(file.lastModified).toISOString()
  if (item.destination.item_id) body.item_id = item.destination.item_id
  else if (item.destination.date) body.date = item.destination.date
  if (file?.type && /^[a-zA-Z0-9.+_-]+\/[a-zA-Z0-9.+_-]+$/.test(file.type)) body.declared_mime = file.type
  if (preview) {
    const long = Math.max(preview.width, preview.height)
    const short = Math.min(preview.width, preview.height)
    if (short >= 1 && long <= 16384 && long / short <= 20) {
      body.width = preview.width
      body.height = preview.height
    }
  }
  return body
}

/** Refused before anything is sent: a video, or bigger than the book allows. */
function localRefusal(file: File, maxFileBytes: number | null): UploadItem['error'] | null {
  if (file.type.startsWith('video/') || /\.(mov|mp4|m4v|avi|mkv|webm|3gp)$/i.test(file.name))
    return { code: 'video_not_supported' }
  if (maxFileBytes !== null && file.size > maxFileBytes)
    return { code: 'payload_too_large', size: file.size, limit: maxFileBytes }
  return null
}

export interface AddOptions {
  bookId: string
  owner: string
  destination: AlbumDestination
  /** From the album summary, when known: bigger files are refused at once. */
  maxFileBytes: number | null
}

/**
 * The upload queue: one per app, so uploads go on while the person moves to
 * another page. Photos go in order, two at a time; a failure that may pass
 * (no answer, a busy server) waits and tries again by itself; the rest stop
 * with a reason and 重试.
 */
export function createUploadQueue(deps: UploadDeps, storage?: UploadStorage) {
  let items: UploadItem[] = []
  const listeners = new Set<() => void>()
  const previews = new Map<string, PreparedPreview | null>()
  const aborts = new Map<string, AbortController>()
  let timer: (() => void) | null = null
  let seq = 0

  const persist = () => {
    storage?.save(
      items
        .filter((i) => !isFinished(i) && !(i.status === 'failed' && !i.retryable))
        .map((i) => ({
          key: i.key,
          bookId: i.bookId,
          owner: i.owner,
          name: i.name,
          size: i.size,
          destination: i.destination,
          sha256: i.sha256,
          photoId: i.photo?.id ?? i.savedPhotoId,
        })),
    )
  }

  const emit = (save = true) => {
    items = [...items]
    if (save) persist()
    listeners.forEach((l) => l())
  }

  const update = (key: string, patch: Partial<UploadItem>, save = true) => {
    const i = items.findIndex((x) => x.key === key)
    if (i < 0) return
    items[i] = { ...items[i]!, ...patch }
    emit(save)
  }

  const get = (key: string) => items.find((x) => x.key === key)

  // Earlier visits: shown as "pick it again".
  for (const s of storage?.load() ?? []) {
    const { photoId, ...rest } = s
    items.push({ ...rest, savedPhotoId: photoId, file: null, status: 'needsFile', loaded: 0, attempts: 0 })
  }

  function ready(item: UploadItem, now: number): boolean {
    if (item.status === 'queued') return true
    if (item.status !== 'waiting' || !item.wait) return false
    if (item.wait.reason === 'offline') return deps.online()
    return item.wait.until !== null && item.wait.until <= now
  }

  function schedule() {
    timer?.()
    timer = null
    const next = items
      .filter((i) => i.status === 'waiting' && i.wait?.until != null)
      .reduce<number | null>((min, i) => (min === null || i.wait!.until! < min ? i.wait!.until! : min), null)
    if (next !== null) timer = deps.later(pump, Math.max(0, next - deps.now()))
  }

  function pump() {
    const now = deps.now()
    let running = items.filter(isActive).length
    for (const item of items) {
      if (running >= MAX_PARALLEL) break
      if (!ready(item, now)) continue
      running++
      void run(item.key)
    }
    schedule()
  }

  async function step<T>(key: string, s: Step, fn: () => Promise<T>): Promise<{ ok: true; value: T } | Outcome> {
    try {
      return { ok: true, value: await fn() }
    } catch (err) {
      const item = get(key)
      return classify(err, s, item?.attempts ?? 0, deps.online())
    }
  }

  async function settle(key: string, outcome: Outcome) {
    const item = get(key)
    if (!item) return
    switch (outcome.kind) {
      case 'aborted':
        return
      case 'wait': {
        const until = outcome.ms === null ? null : deps.now() + outcome.ms
        const attempts = item.attempts + (outcome.countsAsTry ? 1 : 0)
        // Nothing else is uploading, so no registration will free up: say so instead of waiting forever.
        if (outcome.reason === 'reservation' && !items.some((i) => i.key !== key && isActive(i))) {
          update(key, { status: 'failed', error: { code: 'upload_reservation_limit' }, retryable: true })
          return
        }
        update(key, { status: 'waiting', wait: { reason: outcome.reason, until }, attempts })
        return
      }
      case 'reregister':
        update(key, { status: 'queued', photo: undefined, contentSent: false, attempts: item.attempts + 1 })
        return
      case 'resend':
        update(key, { status: 'queued', contentSent: false, attempts: item.attempts + 1 })
        return
      case 'fail':
        if (outcome.cancelRegistration && item.photo) {
          await deps.cancel(item.bookId, item.photo).catch(() => undefined)
          deps.changed(item.bookId)
        }
        update(key, {
          status: 'failed',
          error: outcome.error,
          retryable: outcome.retryable,
          photo: outcome.cancelRegistration ? undefined : item.photo,
        })
        return
    }
  }

  async function run(key: string) {
    const ctl = new AbortController()
    aborts.set(key, ctl)
    try {
      const outcome = await attempt(key, ctl.signal)
      if (outcome) await settle(key, outcome)
    } finally {
      aborts.delete(key)
      // A slot is free: a photo waiting for a registration slot may go now.
      const self = get(key)
      if (self && (isFinished(self) || self.status === 'failed'))
        items = items.map((i) =>
          i.status === 'waiting' && i.wait?.reason === 'reservation'
            ? { ...i, wait: { reason: 'reservation', until: 0 } }
            : i,
        )
      pump()
    }
  }

  /** One pass through the steps; returns what went wrong, or null when done or skipped. */
  async function attempt(key: string, signal: AbortSignal): Promise<Outcome | null> {
    let item = get(key)
    if (!item?.file) return null
    const file = item.file
    update(key, { status: 'preparing', wait: undefined, error: undefined }, false)
    if (!item.sha256 || !previews.has(key)) {
      const sha = await step(key, 'register', () => deps.hash(file, signal))
      if (!('ok' in sha)) return sha
      const preview = await deps.makePreview(file).catch(() => null)
      previews.set(key, preview)
      update(key, { sha256: sha.value })
    }
    item = get(key)!
    const preview = previews.get(key) ?? null
    if (!item.photo) {
      update(key, { status: 'registering' }, false)
      const reg = await step(key, 'register', () =>
        deps.register(item!.bookId, registerBody(item!, item!.sha256!, preview)),
      )
      if (!('ok' in reg)) return reg
      const { photo, existing } = reg.value
      if (existing && photo.state !== 'uploading') {
        update(key, { status: 'skipped', photo, wasDeleted: photo.state === 'deleted' })
        previews.delete(key)
        return null
      }
      update(key, { photo })
    }
    item = get(key)!
    const id = item.photo!.id
    if (!item.contentSent) {
      update(key, { status: 'uploading', loaded: 0 }, false)
      const put = await step(key, 'content', () =>
        deps.putContent(item!.bookId, id, file, (loaded) => update(key, { loaded }, false), signal),
      )
      if (!('ok' in put)) return put
      update(key, { contentSent: true, loaded: item.size })
    }
    update(key, { status: 'finishing' }, false)
    if (preview) {
      const sent = await step(key, 'preview', () => deps.putPreview(item!.bookId, id, preview.blob, signal))
      // A preview the server will not take is not worth stopping for; a busy server or no network is.
      if (!('ok' in sent) && (sent.kind === 'wait' || sent.kind === 'aborted')) return sent
    }
    const done = await step(key, 'complete', () => deps.complete(item!.bookId, id))
    if (!('ok' in done)) return done
    previews.delete(key)
    update(key, { status: 'done', photo: done.value, wait: undefined })
    deps.changed(item.bookId)
    return null
  }

  return {
    subscribe(fn: () => void) {
      listeners.add(fn)
      return () => listeners.delete(fn)
    },
    getItems: () => items,

    add(files: File[], opts: AddOptions) {
      for (const file of files) {
        const refusal = localRefusal(file, opts.maxFileBytes)
        // The same file picked again after a reload: go on with what is known (the server finds the registration).
        const known = items.find(
          (i) => i.status === 'needsFile' && i.bookId === opts.bookId && i.name === file.name && i.size === file.size,
        )
        if (known && !refusal) {
          items = items.map((i) => (i === known ? { ...i, file, status: 'queued', attempts: 0 } : i))
          continue
        }
        items.push({
          key: `u${Date.now().toString(36)}-${seq++}`,
          bookId: opts.bookId,
          owner: opts.owner,
          file,
          name: file.name,
          size: file.size,
          destination: opts.destination,
          status: refusal ? 'failed' : 'queued',
          error: refusal ?? undefined,
          retryable: refusal ? false : undefined,
          loaded: 0,
          attempts: 0,
        })
      }
      emit()
      pump()
    },

    /** 重试: from the start of the step that failed, with the same registration. */
    retry(key: string) {
      const item = get(key)
      if (!item?.file || item.status !== 'failed' || item.retryable === false) return
      update(key, { status: 'queued', error: undefined, attempts: 0 })
      pump()
    },

    /** 放弃 / 移除: stop it, and cancel its registration so it does not hold the quota. */
    async remove(key: string) {
      const item = get(key)
      if (!item) return
      aborts.get(key)?.abort()
      items = items.filter((i) => i.key !== key)
      previews.delete(key)
      emit()
      if (item.photo?.state === 'uploading' && !isFinished(item)) {
        await deps.cancel(item.bookId, item.photo).catch(() => undefined)
        deps.changed(item.bookId)
      }
      pump()
    },

    /** Drop the finished ones from the list. */
    clearFinished(bookId: string) {
      items = items.filter((i) => i.bookId !== bookId || !isFinished(i))
      emit()
    },

    /** The network is back, or the page came to the front: go on. */
    wake() {
      pump()
    },
  }
}

export type UploadQueue = ReturnType<typeof createUploadQueue>
