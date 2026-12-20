import { useEffect, useState, useSyncExternalStore } from 'react'
import { useMe } from '@/api/me'
import { onOutboxChange, outboxStore, type QueuedExpense } from './store'
import { onSendingChange, sendingKey } from './runtime'

/**
 * The unsent expenses of the person logged in, in one book, oldest first,
 * and the one on its way. Someone else's are never returned.
 */
export function useOutboxItems(bookId: string): { items: QueuedExpense[]; sending: string | null } {
  const owner = useMe().data?.id ?? null
  const scope = owner ? `${owner}\n${bookId}` : null
  // Tagged with whose and which book they were read for: a change of either shows nothing until read again.
  const [read, setRead] = useState<{ scope: string; items: QueuedExpense[] } | null>(null)
  const sending = useSyncExternalStore(onSendingChange, sendingKey, sendingKey)
  useEffect(() => {
    const store = outboxStore()
    if (!store || !owner || !scope) return
    let alive = true
    const load = () =>
      void store
        .all()
        .then((all) => {
          if (!alive) return
          const items = all
            .filter((i) => i.owner === owner && i.bookId === bookId)
            .sort((a, b) => a.createdAt - b.createdAt)
          setRead({ scope, items })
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
  }, [bookId, owner, scope])
  return { items: read && read.scope === scope ? read.items : [], sending }
}
