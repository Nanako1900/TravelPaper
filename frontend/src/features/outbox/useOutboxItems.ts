import { useEffect, useState, useSyncExternalStore } from 'react'
import { useMe } from '@/api/me'
import { onOutboxChange, outboxStore, type QueuedExpense } from './store'
import { onSendingChange, sendingKey } from './runtime'

/**
 * The unsent expenses of the person logged in, in one book, oldest first,
 * and the one on its way. Someone else's are never returned.
 */
export function useOutboxItems(bookId: string): { items: QueuedExpense[]; sending: string | null } {
  return useMyOutbox(bookId, 'in')
}

/**
 * My unsent expenses whose book is not among `openable` (the books I can open
 * now): I left it or it was deleted, so every try is refused. `null` while
 * that list is not known for sure: nothing is returned then.
 */
export function useOutboxOutside(openable: string[] | null): QueuedExpense[] {
  return useMyOutbox(openable ? [...openable].sort().join('\n') : null, 'outside').items
}

/** `in`: the items of book `scope`; `outside`: those of no book in `scope` (ids, one per line). null reads nothing. */
function useMyOutbox(scope: string | null, mode: 'in' | 'outside'): { items: QueuedExpense[]; sending: string | null } {
  const owner = useMe().data?.id ?? null
  const key = owner && scope !== null ? `${owner}\n${scope}` : null
  // Tagged with whose and what they were read for: a change of either shows nothing until read again.
  const [read, setRead] = useState<{ key: string; items: QueuedExpense[] } | null>(null)
  const sending = useSyncExternalStore(onSendingChange, sendingKey, sendingKey)
  useEffect(() => {
    const store = outboxStore()
    if (!store || !owner || !key || scope === null) return
    const ids = new Set(scope.split('\n'))
    const pick = (i: QueuedExpense) => (mode === 'in' ? i.bookId === scope : !ids.has(i.bookId))
    let alive = true
    const load = () =>
      void store
        .all()
        .then((all) => {
          if (!alive) return
          const items = all.filter((i) => i.owner === owner && pick(i)).sort((a, b) => a.createdAt - b.createdAt)
          setRead({ key, items })
        })
        .catch(() => undefined)
    load()
    const stop = onOutboxChange(load)
    // Each item's try ends with `sending` back to null: read again, it may now be 没记上 or gone.
    const stopSending = onSendingChange(load)
    return () => {
      alive = false
      stop()
      stopSending()
    }
  }, [owner, key, scope, mode])
  return { items: read && read.key === key ? read.items : [], sending }
}
