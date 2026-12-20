import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, Navigate, useParams } from 'react-router'
import type { DayJournal } from '@/api/book.types'
import { useBook, useNamedMembers } from '@/api/books'
import { isApiError } from '@/api/errors'
import { useDayJournal, usePutJournal } from '@/api/journal'
import { keys } from '@/api/keys'
import type { Journal } from '@/api/types'
import { routes } from '@/app/paths'
import {
  Card,
  ConflictNotice,
  ErrorState,
  LoadingRegion,
  MemberAvatar,
  PageHeader,
  Skeleton,
  useUndoToast,
} from '@/components/ui'
import { copy } from '@/copy'
import { Markdown } from '@/features/book/Markdown'
import { plainText } from '@/features/book/markdownParse'
import { anchor } from '@/features/book/readerLogic'
import { useUndo } from '@/features/ledger/useUndo'
import { useBookId } from '@/layouts/useBookId'
import { errorText, isConflict } from '@/lib/errors'
import { addDays, formatDayLabel, formatTimestamp } from '@/lib/time'
import { JournalEditor } from './JournalEditor'

const j = copy.book.journal

interface Conflict {
  theirs: Journal
  text: string
}

function DayLinks({ bookId, date, start, end }: { bookId: string; date: string; start: string; end: string }) {
  const prev = addDays(date, -1)
  const next = addDays(date, 1)
  return (
    <nav aria-label={copy.book.reader.toc} className="flex justify-between px-page text-[14px]">
      {prev >= start ? (
        <Link to={routes.journal(bookId, prev)} className="inline-flex min-h-target items-center">
          {j.prev}
        </Link>
      ) : (
        <span />
      )}
      {next <= end && (
        <Link to={routes.journal(bookId, next)} className="inline-flex min-h-target items-center">
          {j.next}
        </Link>
      )}
    </nav>
  )
}

/** 手记 /b/:bookId/book/journal/:date — read everyone's, write only mine (product design §7.4). */
export function JournalPage() {
  const bookId = useBookId()
  const date = useParams().date ?? ''
  const qc = useQueryClient()
  const toast = useUndoToast()
  const undo = useUndo(bookId)
  const overview = useBook(bookId)
  const journal = useDayJournal(bookId, date)
  const put = usePutJournal(bookId)
  const [conflict, setConflict] = useState<Conflict | null>(null)
  const members = useNamedMembers(bookId, overview.data?.members)

  const book = overview.data?.book
  if (book && (date < book.start_date || date > book.end_date)) return <Navigate to={routes.book(bookId)} replace />

  const nameOf = (id: string) => members.find((m) => m.id === id)?.name ?? copy.book.reader.untitledMember
  const mine = journal.data?.entries.find((e) => e.member_id === book?.me) ?? null
  const others = journal.data?.entries.filter((e) => e.member_id !== book?.me) ?? []

  const save = (text: string, base: Journal | null) => {
    setConflict(null)
    const body = text.trim() ? text : null
    put.mutate(
      { date, mine: base, body_md: body },
      {
        onSuccess: ({ changeSetId }) =>
          toast.show({ message: body ? j.toastSaved : j.toastRemoved, onUndo: undo(changeSetId) }),
        onError: (err) => {
          const current = isApiError(err) ? (err.details.current as Journal | undefined) : undefined
          if (isConflict(err) && current) setConflict({ theirs: current, text })
          else toast.show({ message: errorText(err) })
        },
      },
    )
  }

  const useTheirs = () => {
    if (!conflict) return
    const theirs = conflict.theirs
    qc.setQueryData<DayJournal>(keys.journal(bookId, date), (old) =>
      old ? { ...old, entries: [...old.entries.filter((e) => e.member_id !== theirs.member_id), theirs] } : old,
    )
    setConflict(null)
  }

  const label = formatDayLabel(date)
  const loading = !journal.data || !overview.data
  const error = journal.error ?? overview.error

  return (
    <div className="flex flex-col gap-4">
      <PageHeader title={j.title(label)} backTo={`${routes.book(bookId)}#${anchor.day(date)}`} />
      <p className="m-0 px-page text-secondary text-ink-2">{j.intro}</p>
      {error ? (
        <div className="px-page">
          <ErrorState error={error} onRetry={() => Promise.all([journal.refetch(), overview.refetch()])} />
        </div>
      ) : loading || !book ? (
        <LoadingRegion>
          <div className="flex flex-col gap-3 px-page">
            <Skeleton className="h-40 w-full rounded-card" />
            <Skeleton className="h-24 w-full rounded-card" />
          </div>
        </LoadingRegion>
      ) : (
        <>
          <section aria-label={j.mine} className="px-page">
            <Card className="flex flex-col gap-3">
              {conflict && (
                <ConflictNotice
                  by={copy.common.you}
                  theirs={plainText(conflict.theirs.body_md).slice(0, 120)}
                  onUseTheirs={useTheirs}
                  onUseMine={() => save(conflict.text, conflict.theirs)}
                  busy={put.isPending}
                />
              )}
              {book.archived ? (
                mine ? (
                  <Markdown
                    source={mine.body_md}
                    headingLevel={3}
                    className="text-[15px] leading-7 [--tp-md-bg:var(--color-surface)]"
                  />
                ) : (
                  <p className="m-0 text-ink-3">{j.nothingYet}</p>
                )
              ) : (
                <JournalEditor
                  key={`${date}:${mine?.id ?? 'new'}:${mine?.version ?? 0}`}
                  mine={mine}
                  savedLabel={mine ? j.savedAt(formatTimestamp(mine.updated_at, book.timezone)) : null}
                  saving={put.isPending}
                  onSave={(text) => save(text, mine)}
                />
              )}
            </Card>
          </section>
          <section aria-labelledby="journal-others" className="flex flex-col gap-3 px-page">
            <h2 id="journal-others" className="m-0 text-section font-bold">
              {j.others}
            </h2>
            {others.length === 0 && <p className="m-0 text-secondary text-ink-3">{j.nobody}</p>}
            {others.map((e) => {
              const m = members.find((x) => x.id === e.member_id)
              return (
                <Card
                  as="article"
                  key={e.id}
                  aria-label={copy.book.reader.journalOf(nameOf(e.member_id))}
                  className="flex flex-col gap-2"
                >
                  <div className="flex items-center gap-2 text-[14px] font-semibold">
                    {m && <MemberAvatar member={m} size="sm" />}
                    {nameOf(e.member_id)}
                  </div>
                  <Markdown
                    source={e.body_md}
                    headingLevel={3}
                    className="text-[15px] leading-7 [--tp-md-bg:var(--color-surface)]"
                  />
                </Card>
              )
            })}
          </section>
          <DayLinks bookId={bookId} date={date} start={book.start_date} end={book.end_date} />
        </>
      )}
    </div>
  )
}
