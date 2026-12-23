import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useId, useRef, useState } from 'react'
import { putConnectionInCache, useUpdateAiConnection } from '@/api/ai'
import type { AiConnection, AiConnectionPatch } from '@/api/ai.types'
import { useBooks } from '@/api/books'
import { isApiError } from '@/api/errors'
import {
  BottomSheet,
  Button,
  Choice,
  ConflictNotice,
  ErrorState,
  FieldGroup,
  Skeleton,
  useUndoToast,
} from '@/components/ui'
import { copy } from '@/copy'
import { ai as aiCopy } from '@/copy/ai'
import { errorText, isConflict } from '@/lib/errors'
import { scopeLine } from './describe'
import { previousOf } from './useConnectionActions'

const t = aiCopy.scope

type Scope = Pick<AiConnection, 'book_ids' | 'access' | 'can_create_books'>

const sameBooks = (a: string[], b: string[]) => a.length === b.length && a.every((id) => b.includes(id))

/** Only what I changed since `seen`, to write onto `on`, the connection as it is now: the rest keeps its stored value. */
function changed(seen: Scope, mine: Scope, on: Scope): AiConnectionPatch {
  const patch: AiConnectionPatch = {}
  if (!sameBooks(mine.book_ids, seen.book_ids)) patch.book_ids = mine.book_ids
  if (mine.access !== seen.access) patch.access = mine.access
  if (mine.can_create_books !== seen.can_create_books) patch.can_create_books = mine.can_create_books
  // The server refuses read-only that may still open books, also when that was turned on meanwhile.
  if (patch.access === 'read' && on.can_create_books) patch.can_create_books = false
  return patch
}

interface ScopeSheetProps {
  conn: AiConnection
  onClose: () => void
}

/**
 * 改范围: which books, read-only or may write, may open new books (the same three as the consent page).
 * Mounted once per opening, so an answer that finds it unmounted (closed, or the page left) is a late one.
 */
export function ScopeSheet({ conn, onClose }: ScopeSheetProps) {
  const formId = useId()
  const qc = useQueryClient()
  const toast = useUndoToast()
  const books = useBooks()
  const update = useUpdateAiConnection()
  // The connection as the form was filled from it. It stays when the list is read again behind the sheet:
  // what I changed is measured against this, and its version is the one I saw.
  const [seen, setSeen] = useState(conn)
  const [theirs, setTheirs] = useState<AiConnection | null>(null)
  const [bookIds, setBookIds] = useState<ReadonlySet<string>>(new Set(conn.book_ids))
  const [access, setAccess] = useState(conn.access)
  const [canCreate, setCanCreate] = useState(conn.can_create_books)
  // Opening a book is a write: read-only with "能替我开新书" is never saved.
  const mayCreate = access === 'write' && canCreate
  // GET /books also lists books deleted in the last 7 days (api.md), with `deleted_at`.
  const mine = (books.data?.items ?? []).filter((b) => !('deleted_at' in b && b.deleted_at))

  const here = useRef(false)
  useEffect(() => {
    here.current = true
    return () => {
      here.current = false
    }
  }, [])

  const toggle = (id: string) =>
    setBookIds((s) => {
      const next = new Set(s)
      if (!next.delete(id)) next.add(id)
      return next
    })

  const undo = (next: AiConnection, patch: AiConnectionPatch) => () =>
    update.mutateAsync({ id: next.id, version: next.version, patch }).then(
      () => toast.show({ message: aiCopy.toast.undone }),
      (err: unknown) => toast.show({ message: errorText(err) }),
    )

  const send = (on: AiConnection, patch: AiConnectionPatch) =>
    // The promise, not mutate's callbacks: those do not run once the sheet is gone.
    update.mutateAsync({ id: on.id, version: on.version, patch }).then(
      (next) => {
        if (here.current) onClose()
        toast.show({ message: aiCopy.toast.scopeSaved, onUndo: undo(next, previousOf(on, patch)) })
      },
      (err: unknown) => {
        const current = isApiError(err) ? (err.details.current as AiConnection | undefined) : undefined
        if (!isConflict(err) || !current) return toast.show({ message: errorText(err) })
        // The card behind shows what is stored now, whatever I choose.
        putConnectionInCache(qc, current)
        if (here.current) setTheirs(current)
        else toast.show({ message: copy.error.conflictLate })
      },
    )

  /** Save what I changed onto `on`: the connection I saw, or after a conflict the one stored now. */
  const save = (on: AiConnection) => {
    // Keep books the list does not show (e.g. still loading), so saving never drops them silently.
    const patch = changed(seen, { book_ids: [...bookIds], access, can_create_books: mayCreate }, on)
    setTheirs(null)
    if (on.access === 'read' && !patch.access && patch.can_create_books) {
      // It may not write any more, and I did not ask for that: go on from read-only and let me choose.
      setSeen(on)
      setAccess('read')
      if (!patch.book_ids) setBookIds(new Set(on.book_ids))
    } else if (Object.keys(patch).length === 0) {
      toast.show({ message: copy.itinerary.editor.noChange })
      onClose()
    } else void send(on, patch)
  }

  const pickTheirs = (current: AiConnection) => {
    setSeen(current)
    setBookIds(new Set(current.book_ids))
    setAccess(current.access)
    setCanCreate(current.can_create_books)
    setTheirs(null)
  }

  return (
    <BottomSheet
      open
      onClose={onClose}
      title={t.title(conn.client_name)}
      footer={
        <Button type="submit" form={formId} variant="primary" block busy={update.isPending}>
          {update.isPending ? t.saving : t.save}
        </Button>
      }
    >
      <form
        id={formId}
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault()
          save(seen)
        }}
      >
        {theirs && (
          <ConflictNotice
            theirs={scopeLine(theirs, books.data?.items)}
            onUseTheirs={() => pickTheirs(theirs)}
            onUseMine={() => save(theirs)}
            busy={update.isPending}
          />
        )}
        <FieldGroup legend={t.books} hint={t.booksHint}>
          {books.isPending && <Skeleton className="h-11" />}
          {books.isError && (
            <ErrorState title={t.booksLoadFailed} error={books.error} onRetry={() => books.refetch()} />
          )}
          {books.isSuccess && mine.length === 0 && <p className="m-0 text-secondary text-ink-3">{t.noBooksYet}</p>}
          <div className="flex flex-wrap gap-2">
            {mine.map((b) => (
              <Choice
                key={b.id}
                type="checkbox"
                label={b.title}
                checked={bookIds.has(b.id)}
                onChange={() => toggle(b.id)}
              />
            ))}
          </div>
        </FieldGroup>
        <FieldGroup legend={t.access}>
          <div className="flex flex-wrap gap-2">
            {(['read', 'write'] as const).map((a) => (
              <Choice
                key={a}
                type="radio"
                name={`${formId}-access`}
                label={t[a]}
                checked={access === a}
                onChange={() => setAccess(a)}
              />
            ))}
          </div>
        </FieldGroup>
        <div className="flex flex-col gap-1">
          <Choice
            type="checkbox"
            label={t.canCreate}
            checked={mayCreate}
            disabled={access !== 'write'}
            onChange={() => setCanCreate((v) => !v)}
          />
          {access !== 'write' && <p className="m-0 text-label text-ink-3">{t.canCreateNeedsWrite}</p>}
        </div>
      </form>
    </BottomSheet>
  )
}
