import { useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { useInbox } from '@/api/attachments'
import { useBook, useNamedMembers } from '@/api/books'
import type { Attachment, BookOverview } from '@/api/types'
import { routes } from '@/app/paths'
import { Button, EmptyState, ErrorState, PageHeader } from '@/components/ui'
import { copy } from '@/copy'
import { FilePickers, UploadList, useOpenAttachment, useUploads } from '@/features/attachments'
import { useExpenseSheet } from '@/features/ledger/sheet/useExpenseSheet'
import { useBookId } from '@/layouts/useBookId'
import { FileTargetSheet } from './FileTargetSheet'
import { InboxGrid } from './InboxGrid'
import { InboxItemSheet } from './InboxItemSheet'
import { InboxSkeleton } from './InboxSkeleton'
import { useInboxActions } from './useInboxActions'

const t = copy.inbox

/** /b/:bookId/inbox 待整理 (product design §8.1–§8.2): my own pictures, waiting to be filed. */
export function InboxPage() {
  const bookId = useBookId()
  const overview = useBook(bookId)
  const inbox = useInbox(bookId)

  if (overview.isPending || inbox.isPending) return <InboxSkeleton bookId={bookId} />
  if (overview.isSuccess && inbox.isSuccess)
    return (
      <InboxView
        overview={overview.data}
        items={inbox.data.items}
        more={inbox.data.hasMore ? { busy: inbox.isFetchingNextPage, load: () => void inbox.fetchNextPage() } : null}
      />
    )
  const failed = overview.isError ? overview : inbox
  return (
    <div className="flex flex-col gap-4">
      <PageHeader title={t.title} backTo={routes.today(bookId)} />
      <div className="px-page">
        <ErrorState error={failed.error} onRetry={() => failed.refetch()} />
      </div>
    </div>
  )
}

type Sheet = { kind: 'item' | 'file'; id: string } | null

interface InboxViewProps {
  overview: BookOverview
  items: Attachment[]
  /** The list is paged (100 at a time): the next page, while there is one. */
  more: { busy: boolean; load: () => void } | null
}

function InboxView({ overview, items, more }: InboxViewProps) {
  const { book, days } = overview
  const members = useNamedMembers(book.id, overview.members)
  const navigate = useNavigate()
  const uploads = useUploads(book.id)
  const actions = useInboxActions(book.id)
  const viewer = useOpenAttachment(book.id)
  const expenseSheet = useExpenseSheet(book, members)
  const [sheet, setSheet] = useState<Sheet>(null)
  const readOnly = book.archived
  const current = sheet ? items.find((a) => a.id === sheet.id) : undefined
  const close = () => {
    actions.reset()
    setSheet(null)
  }
  const open = (a: Attachment) => {
    actions.reset()
    setSheet({ kind: 'item', id: a.id })
  }

  const recordExpense = (att: Attachment) => {
    close()
    expenseSheet.open({
      kind: 'create',
      fromAttachment: att,
      onCreated: (res) => {
        if (res.expense)
          actions.file(
            att,
            { type: 'expense', id: res.expense.id },
            { changeSet: res.changeSetId, message: t.toast.recorded },
          )
      },
    })
  }

  return (
    <div className="flex flex-col gap-1 pb-6">
      <PageHeader title={t.title} eyebrow={t.eyebrow} backTo={routes.today(book.id)} />
      <div className="flex flex-col gap-3 px-page pt-2">
        <p className="m-0 text-secondary text-ink-2">{t.intro}</p>
        {!readOnly && <FilePickers onFiles={uploads.add} cameraVariant="primary" />}
        <UploadList uploads={uploads} />
      </div>
      <div className="flex flex-col gap-3 px-page pt-4">
        {items.length === 0 ? (
          <EmptyState message={t.empty} onAskAi={readOnly ? undefined : () => void navigate(routes.connectAi())} />
        ) : (
          <section aria-label={t.count(items.length)}>
            <InboxGrid book={book} items={items} onOpen={open} />
          </section>
        )}
        {more && (
          <Button className="self-start" busy={more.busy} onClick={more.load}>
            {t.more}
          </Button>
        )}
        <p className="m-0 text-secondary text-ink-3">
          {t.aiLine}{' '}
          <Link to={routes.connectAi()} className="font-medium">
            {t.connectAi}
          </Link>
        </p>
      </div>
      {sheet && (sheet.kind === 'item' || actions.conflict || actions.error) && current && (
        <InboxItemSheet
          book={book}
          members={members}
          attachment={current}
          actions={actions}
          onView={() => viewer.open(current)}
          onFileTo={() => setSheet({ kind: 'file', id: current.id })}
          onNewExpense={() => recordExpense(current)}
          onClose={close}
        />
      )}
      {sheet?.kind === 'file' && !actions.conflict && !actions.error && current && (
        <FileTargetSheet
          book={book}
          days={days}
          busy={actions.busy}
          onPick={(o) => actions.file(current, { type: o.type, id: o.id }, { onDone: close })}
          onClose={() => setSheet({ kind: 'item', id: current.id })}
        />
      )}
      {viewer.element}
      {expenseSheet.element}
    </div>
  )
}
