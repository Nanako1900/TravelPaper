import {
  persistQueryClientRestore,
  persistQueryClientSubscribe,
  type PersistedClient,
  type Persister,
} from '@tanstack/query-persist-client-core'
import type { Query, QueryClient } from '@tanstack/react-query'
import { ownerOf, scrubForStorage, shouldPersistQuery } from './policy'
import type { KeyValueStore } from './store'

/** The storage key of the cache (one value). */
export const CACHE_KEY = 'query-cache'
/** A copy older than this is dropped at launch. A trip is rarely longer; older answers mislead more than they help. */
export const CACHE_MAX_AGE = 7 * 24 * 60 * 60_000
/** Writes are batched: at most one every this many ms (and once more when the app goes to the background). */
export const CACHE_THROTTLE_MS = 1000

export interface LocalCacheOptions {
  client: QueryClient
  /** null: this browser cannot store anything; everything still works, only without the copy. */
  store: KeyValueStore | null
  /** The app version. A copy written by another version is dropped. */
  buster: string
  /** Called whenever the copy is thrown away because the person changed (or left). */
  onForget?: () => void
}

export interface LocalCache {
  /** Put the stored answers into the client. Resolves within `timeoutMs` whatever the storage does. */
  restore(timeoutMs: number): Promise<void>
  /** Keep the copy up to date from now on, and watch who is logged in. Returns a stop function. */
  start(): () => void
  /** Write any batched change now. */
  flush(): Promise<void>
  /** Drop the stored copy (the in-memory cache is left alone). */
  remove(): Promise<void>
}

const isMeQuery = (q: Query) => q.queryKey.length === 1 && q.queryKey[0] === 'me'

function isPersistedClient(v: unknown): v is PersistedClient {
  return Boolean(v && typeof v === 'object' && 'timestamp' in v && 'clientState' in v)
}

/**
 * The query cache, kept on this device so a launch shows the last answers at
 * once while fresh ones are fetched. Isolation: the copy belongs to the person
 * in its `['me']` answer; it is never written without one, and as soon as the
 * server names someone else (or nobody) the copy and every cached answer but
 * `['me']` are thrown away before anything else is fetched for them.
 */
export function createLocalCache({ client, store, buster, onForget }: LocalCacheOptions): LocalCache {
  let pending: PersistedClient | null = null
  let timer: ReturnType<typeof setTimeout> | null = null
  let abandoned = false
  /** Whose answers are in the client: undefined until known. */
  let owner: string | null | undefined

  const write = async () => {
    if (timer) clearTimeout(timer)
    timer = null
    const next = pending
    pending = null
    if (!next || !store) return
    const clientState = scrubForStorage(next.clientState)
    const who = ownerOf(clientState)
    try {
      // Nobody logged in, or not yet known for sure: nothing is kept.
      if (!who || who !== owner) await store.remove(CACHE_KEY)
      else await store.set(CACHE_KEY, { ...next, clientState })
    } catch {
      // Full or cleared by the system: fall back to no copy at all.
      await store.remove(CACHE_KEY).catch(() => undefined)
    }
  }

  const persister: Persister = {
    persistClient: (pc) => {
      pending = pc
      timer ??= setTimeout(() => void write(), CACHE_THROTTLE_MS)
    },
    restoreClient: async () => {
      if (!store) return undefined
      const value = await store.get(CACHE_KEY).catch(() => undefined)
      // Too late: the app already started without it, and has fresher answers by now.
      if (abandoned || !isPersistedClient(value)) return undefined
      return value
    },
    removeClient: async () => {
      pending = null
      await store?.remove(CACHE_KEY).catch(() => undefined)
    },
  }

  const forget = (next: string | null) => {
    owner = next
    void persister.removeClient()
    onForget?.()
    const notMe = (q: Query) => !isMeQuery(q)
    // Logged out: drop everything. Someone else: start over and fetch what is on screen for them.
    if (next === null) client.removeQueries({ predicate: notMe })
    else void client.resetQueries({ predicate: notMe })
  }

  const watchIdentity = () =>
    client.getQueryCache().subscribe((event) => {
      if (event.type !== 'updated' || event.action.type !== 'success' || !isMeQuery(event.query)) return
      const data = event.query.state.data as { id?: string } | null | undefined
      const next = data?.id ?? null
      if (owner === undefined) owner = next
      else if (next !== owner) forget(next)
    })

  return {
    async restore(timeoutMs) {
      const restored = persistQueryClientRestore({ queryClient: client, persister, buster, maxAge: CACHE_MAX_AGE })
        .then(() => true)
        .catch(() => true)
      const late = new Promise<false>((r) => setTimeout(() => r(false), timeoutMs))
      if (!(await Promise.race([restored, late]))) abandoned = true
      const me = client.getQueryCache().find({ queryKey: ['me'], exact: true })
      const id = (me?.state.data as { id?: string } | undefined)?.id
      if (id) owner = id
    },
    start() {
      const stopIdentity = watchIdentity()
      const stopSaving = persistQueryClientSubscribe({
        queryClient: client,
        persister,
        buster,
        dehydrateOptions: { shouldDehydrateQuery: shouldPersistQuery, shouldDehydrateMutation: () => false },
      })
      // iOS may end a backgrounded home-screen app without another event: write before that.
      const onHidden = () => {
        if (document.visibilityState === 'hidden') void write()
      }
      const onHide = () => void write()
      document.addEventListener('visibilitychange', onHidden)
      window.addEventListener('pagehide', onHide)
      return () => {
        stopIdentity()
        stopSaving()
        document.removeEventListener('visibilitychange', onHidden)
        window.removeEventListener('pagehide', onHide)
      }
    },
    flush: write,
    remove: () => persister.removeClient() as Promise<void>,
  }
}
