/**
 * Where the local copy of the query cache lives. One value under one key; the
 * cache module never cares which store it is. In the browser it is IndexedDB
 * (async, roomy, and readable from a service worker later); tests use memory.
 * Every failure (private mode, quota, the system clearing storage) is turned
 * into "nothing stored", never an error the user sees.
 */
export interface KeyValueStore {
  get(key: string): Promise<unknown>
  set(key: string, value: unknown): Promise<void>
  remove(key: string): Promise<void>
}

export function memoryStore(): KeyValueStore & { data: Map<string, unknown> } {
  const data = new Map<string, unknown>()
  return {
    data,
    get: (key) => Promise.resolve(structuredClone(data.get(key))),
    set: (key, value) => {
      data.set(key, structuredClone(value))
      return Promise.resolve()
    },
    remove: (key) => {
      data.delete(key)
      return Promise.resolve()
    },
  }
}

const DB_NAME = 'travelpaper'
const STORE = 'kv'

function promised<T>(req: IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    req.onsuccess = () => resolve(req.result)
    req.onerror = () => reject(req.error ?? new Error('idb request failed'))
  })
}

/** IndexedDB, or null where there is none (old browsers, some private modes). */
export function idbStore(): KeyValueStore | null {
  if (typeof indexedDB === 'undefined') return null
  let opening: Promise<IDBDatabase> | null = null
  const open = () => {
    opening ??= new Promise<IDBDatabase>((resolve, reject) => {
      const req = indexedDB.open(DB_NAME, 1)
      req.onupgradeneeded = () => req.result.createObjectStore(STORE)
      req.onsuccess = () => {
        const db = req.result
        // Another tab upgrading, or the system dropping the database: open again next time.
        db.onversionchange = () => {
          db.close()
          opening = null
        }
        db.onclose = () => {
          opening = null
        }
        resolve(db)
      }
      req.onerror = () => {
        opening = null
        reject(req.error ?? new Error('idb open failed'))
      }
    })
    return opening
  }
  const run = async <T>(mode: IDBTransactionMode, fn: (s: IDBObjectStore) => IDBRequest<T>): Promise<T> => {
    const db = await open()
    return promised(fn(db.transaction(STORE, mode).objectStore(STORE)))
  }
  return {
    get: (key) => run('readonly', (s) => s.get(key)),
    set: async (key, value) => {
      await run('readwrite', (s) => s.put(value, key))
    },
    remove: async (key) => {
      await run('readwrite', (s) => s.delete(key))
    },
  }
}
