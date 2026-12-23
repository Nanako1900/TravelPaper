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
import { mayCreate, needsWrite, openForm, toggleBook, toPatch, withConflict } from './scopeForm'
import { previousOf } from './useConnectionActions'

const t = aiCopy.scope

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
  // GET /books also lists books deleted in the last 7 days (api.md), with `deleted_at`.
  const mine = (books.data?.items ?? []).filter((b) => !('deleted_at' in b && b.deleted_at))

  const here = useRef(false)
  useEffect(() => {
    here.current = true
    return () => {
      here.current = false
    }
  }, [])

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
        if (here.current) setForm((f) => withConflict(f, current))
        else toast.show({ message: copy.error.conflictLate })
      },
    )

  /** `on`: the version I saw, or after a conflict the one stored now. */
  const save = (on: AiConnection) => {
    const patch = toPatch(form)
    if (Object.keys(patch).length > 0) return void send(on, patch)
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
          save(form.base)
        }}
      >
        {theirs && (
          <ConflictNotice
            theirs={scopeLine(theirs, books.data?.items)}
            onUseTheirs={() => setForm(openForm(theirs))}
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
      </form>
    </BottomSheet>
  )
}
