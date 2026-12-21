import { useSyncExternalStore } from 'react'
import { completeAlbumPhoto, deleteAlbumPhoto, putAlbumContent, putAlbumPreview, registerAlbumPhoto } from '@/api/album'
import { sha256OfBlob } from '@/lib/sha256'
import { makePreview } from './preview'
import { createUploadQueue, type SavedUpload, type UploadQueue, type UploadStorage } from './uploadQueue'
import type { UploadDeps, UploadItem } from './uploadTypes'

const STORAGE_KEY = 'tp:album-uploads'

/** Only names, sizes, digests and where they go: never the bytes (the originals stay in the phone's photos). */
const localStorageUploads: UploadStorage = {
  load() {
    try {
      const raw = globalThis.localStorage?.getItem(STORAGE_KEY)
      const parsed = raw ? (JSON.parse(raw) as unknown) : []
      return Array.isArray(parsed) ? (parsed as SavedUpload[]) : []
    } catch {
      return []
    }
  },
  save(items) {
    try {
      if (items.length === 0) globalThis.localStorage?.removeItem(STORAGE_KEY)
      else globalThis.localStorage?.setItem(STORAGE_KEY, JSON.stringify(items))
    } catch {
      // Private mode or a full disk: the queue still works, it is only not remembered.
    }
  },
}

let onChanged: (bookId: string) => void = () => undefined

/** The page tells the queue how to refresh the album (it has the query client). */
export function setAlbumChangedHandler(fn: (bookId: string) => void): void {
  onChanged = fn
}

const realDeps: UploadDeps = {
  hash: async (file, signal) => {
    // Native and fast for an ordinary photo; in slices for a big one (api.md 续传准备).
    if (file.size <= 32 * 1024 * 1024 && globalThis.crypto?.subtle) {
      const digest = await crypto.subtle.digest('SHA-256', await file.arrayBuffer())
      return Array.from(new Uint8Array(digest), (b) => b.toString(16).padStart(2, '0')).join('')
    }
    return sha256OfBlob(file, signal)
  },
  makePreview,
  register: registerAlbumPhoto,
  putContent: (bookId, id, file, onProgress, signal) =>
    putAlbumContent(bookId, id, file, (loaded) => onProgress(loaded), signal),
  putPreview: putAlbumPreview,
  complete: completeAlbumPhoto,
  cancel: async (bookId, photo) => void (await deleteAlbumPhoto(bookId, photo)),
  online: () => globalThis.navigator?.onLine ?? true,
  now: () => Date.now(),
  later: (fn, ms) => {
    const t = setTimeout(fn, ms)
    return () => clearTimeout(t)
  },
  changed: (bookId) => onChanged(bookId),
}

let queue: UploadQueue | null = null

/** The app's one upload queue, made on first use. */
export function albumUploads(): UploadQueue {
  if (queue) return queue
  const q = createUploadQueue(realDeps, localStorageUploads)
  queue = q
  if (typeof window !== 'undefined') {
    window.addEventListener('online', () => q.wake())
    document.addEventListener('visibilitychange', () => {
      if (document.visibilityState === 'visible') q.wake()
    })
    // Leaving the page while photos are on their way loses them: the browser asks first.
    window.addEventListener('beforeunload', (e) => {
      if (q.getItems().some((i) => ['preparing', 'registering', 'uploading', 'finishing', 'queued'].includes(i.status)))
        e.preventDefault()
    })
  }
  return q
}

/** Tests only: a queue with fake steps, or null for a fresh real one. */
export function setAlbumUploadsForTests(next: UploadQueue | null): void {
  queue = next
}

const EMPTY: UploadItem[] = []
let lastAll: UploadItem[] | null = null
const byBook = new Map<string, UploadItem[]>()

/** My queued photos in this book (also the ones known from an earlier visit), in the order they were picked. */
export function useAlbumUploads(bookId: string, owner: string | null): UploadItem[] {
  const q = albumUploads()
  return useSyncExternalStore(q.subscribe, () => {
    const all = q.getItems()
    if (all !== lastAll) {
      lastAll = all
      byBook.clear()
    }
    const key = `${bookId}:${owner}`
    let mine = byBook.get(key)
    if (!mine) {
      mine = owner ? all.filter((i) => i.bookId === bookId && i.owner === owner) : EMPTY
      if (mine.length === 0) mine = EMPTY
      byBook.set(key, mine)
    }
    return mine
  })
}
