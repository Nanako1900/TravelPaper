import { useId, useState } from 'react'
import type { AiConnection, AiConnectionPatch } from '@/api/ai.types'
import { useBooks } from '@/api/books'
import { BottomSheet, Button, Choice, ErrorState, FieldGroup, Skeleton } from '@/components/ui'
import { ai as aiCopy } from '@/copy/ai'

const t = aiCopy.scope

interface ScopeSheetProps {
  conn: AiConnection
  busy: boolean
  onSave: (patch: AiConnectionPatch) => void
  onClose: () => void
}

/** 改范围: which books, read-only or may write, may open new books (the same three as the consent page). */
export function ScopeSheet({ conn, busy, onSave, onClose }: ScopeSheetProps) {
  const formId = useId()
  const books = useBooks()
  const [bookIds, setBookIds] = useState<ReadonlySet<string>>(new Set(conn.book_ids))
  const [access, setAccess] = useState(conn.access)
  const [canCreate, setCanCreate] = useState(conn.can_create_books)
  // Opening a book is a write: read-only with "能替我开新书" is never saved.
  const mayCreate = access === 'write' && canCreate
  // GET /books also lists books deleted in the last 7 days (api.md), with `deleted_at`.
  const mine = (books.data?.items ?? []).filter((b) => !('deleted_at' in b && b.deleted_at))

  const toggle = (id: string) =>
    setBookIds((s) => {
      const next = new Set(s)
      if (!next.delete(id)) next.add(id)
      return next
    })

  const submit = () =>
    onSave({
      // Keep books the list does not show (e.g. still loading), so saving never drops them silently.
      book_ids: [...bookIds],
      access,
      can_create_books: mayCreate,
    })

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
          submit()
        }}
      >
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
