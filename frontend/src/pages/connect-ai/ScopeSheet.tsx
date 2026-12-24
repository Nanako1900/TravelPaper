import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useId, useRef, useState } from 'react'
import { putConnectionInCache, useUpdateAiConnection } from '@/api/ai'
import type { AiConnection, AiConnectionPatch } from '@/api/ai.types'
import { readBooksAgain, useBooks } from '@/api/books'
import { isApiError } from '@/api/errors'
import type { BookListEntry } from '@/api/types'
import {
  BottomSheet,
  Button,
  Choice,
  ConflictNotice,
  ErrorState,
  FieldGroup,
  FormFields,
  Skeleton,
  useUndoToast,
} from '@/components/ui'
import { copy } from '@/copy'
import { ai as aiCopy } from '@/copy/ai'
import { errorText, isConflict } from '@/lib/errors'
import { scopeLine } from './describe'
import { mayCreate, needsWrite, onlyTakesBack, openForm, toggleBook, toPatch, withConflict } from './scopeForm'
import { previousOf } from './useConnectionActions'

const t = aiCopy.scope

/** GET /books also lists books deleted in the last 7 days (api.md), with `deleted_at`. */
const inList = (books: BookListEntry[]) => books.filter((b) => !('deleted_at' in b && b.deleted_at))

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
  // Filled once: when the list is read again behind the sheet, what I saw and its version stay.
  const [form, setForm] = useState(() => openForm(conn))
  const { theirs } = form
  const mine = inList(books.data?.items ?? [])
  const [busy, setBusy] = useState(false)

  const here = useRef(false)
  useEffect(() => {
    here.current = true
    return () => {
      here.current = false
    }
  }, [])

  /** The list as last read again here; null while that is on its way, or when it failed. */
  const reread = useRef<{ books: BookListEntry[] | null }>({ books: null })
  const readAgain = async () => {
    const read: typeof reread.current = { books: null }
    // An earlier one that answers later says nothing about the scope as it is now.
    reread.current = read
    read.books = await readBooksAgain(qc).catch(() => null)
    return read.books
  }

  /** Every book of a scope is on the form, or one I am no longer in: missing from the list read again too. */
  const seesAll = (scope: AiConnection) => {
    const again = reread.current.books
    const has = (books: BookListEntry[], id: string) => books.some((b) => b.id === id)
    return scope.book_ids.every((id) => has(mine, id) || (again !== null && !has(inList(again), id)))
  }

  const undo = (next: AiConnection, patch: AiConnectionPatch) => () =>
    update.mutateAsync({ id: next.id, version: next.version, patch }).then(
      () => toast.show({ message: aiCopy.toast.undone }),
      (err: unknown) => toast.show({ message: errorText(err) }),
    )

  /**
   * The scope can hold a book the list does not have yet (opened on another device, or by the AI): never
   * give access to it unseen. False when that is so; the form shows it from now on. A book still missing after
   * reading the list again is one I am no longer in, which the AI cannot reach either.
   */
  const allSeen = async () => {
    const unseen = form.bookIds.filter((id) => !mine.some((b) => b.id === id))
    if (unseen.length === 0) return true
    const fresh = await readAgain()
    if (fresh && !inList(fresh).some((b) => unseen.includes(b.id))) return true
    toast.show({ message: fresh ? t.booksUpdated : t.booksUnread })
    return false
  }

  const onConflict = async (current: AiConnection) => {
    // The card behind shows what is stored now, whatever I choose.
    putConnectionInCache(qc, current)
    const next = withConflict(form, current)
    const reading = here.current ? readAgain() : null
    // Ask only once the form can show every book in their scope, unless mine only takes access back. Until
    // then the next 保存 conflicts again.
    const ready = onlyTakesBack(toPatch(next)) || (await reading)
    if (!here.current) toast.show({ message: copy.error.conflictLate })
    else if (ready) setForm(next)
    else toast.show({ message: t.booksUnread })
  }

  const send = async (on: AiConnection, patch: AiConnectionPatch) => {
    try {
      if (!onlyTakesBack(patch) && !(await allSeen())) return
      // 撤回 after taking access back gives it again: not with a book in the scope that I have not seen.
      const undoable = seesAll(on)
      // mutateAsync, not mutate's callbacks: those do not run once the sheet is gone.
      const next = await update.mutateAsync({ id: on.id, version: on.version, patch })
      if (here.current) onClose()
      toast.show({ message: aiCopy.toast.scopeSaved, onUndo: undoable ? undo(next, previousOf(on, patch)) : undefined })
    } catch (err) {
      const current = isApiError(err) ? (err.details.current as AiConnection | undefined) : undefined
      if (isConflict(err) && current) await onConflict(current)
      else toast.show({ message: errorText(err) })
    }
  }

  /** `on`: the version I saw, or after a conflict the one stored now. */
  const save = (on: AiConnection) => {
    const patch = toPatch(form)
    if (Object.keys(patch).length > 0) {
      setBusy(true)
      return void send(on, patch).finally(() => setBusy(false))
    }
    if (theirs && needsWrite(form)) return setForm({ ...form, base: theirs, theirs: null })
    toast.show({ message: copy.itinerary.editor.noChange })
    onClose()
  }

  return (
    <BottomSheet
      open
      onClose={onClose}
      title={t.title(conn.client_name)}
      footer={
        <Button type="submit" form={formId} variant="primary" block busy={busy}>
          {busy ? t.saving : t.save}
        </Button>
      }
    >
      <form
        id={formId}
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault()
          save(form.base)
        }}
      >
        {theirs && (
          <ConflictNotice
            theirs={scopeLine(theirs, books.data?.items)}
            onUseTheirs={() => setForm(openForm(theirs))}
            onUseMine={() => save(theirs)}
            busy={busy}
          />
        )}
        <FormFields saving={busy} className="flex flex-col gap-4">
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
                  checked={form.bookIds.includes(b.id)}
                  onChange={() => setForm((f) => toggleBook(f, b.id))}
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
                  checked={form.access === a}
                  onChange={() => setForm((f) => ({ ...f, access: a }))}
                />
              ))}
            </div>
          </FieldGroup>
          <div className="flex flex-col gap-1">
            <Choice
              type="checkbox"
              label={t.canCreate}
              checked={mayCreate(form)}
              disabled={form.access !== 'write'}
              onChange={() => setForm((f) => ({ ...f, canCreate: !f.canCreate }))}
            />
            {form.access !== 'write' && <p className="m-0 text-label text-ink-3">{t.canCreateNeedsWrite}</p>}
          </div>
        </FormFields>
      </form>
    </BottomSheet>
  )
}
