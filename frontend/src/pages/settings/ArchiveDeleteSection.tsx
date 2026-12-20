import { useState } from 'react'
import { useNavigate } from 'react-router'
import type { Book, Member } from '@/api/types'
import { routes } from '@/app/paths'
import { Button, ConflictNotice, SectionHeading } from '@/components/ui'
import { copy } from '@/copy'
import { nameOf } from '@/features/ledger/people'
import { ConfirmSheet } from './MemberSheets'
import type { SettingsActions } from './useSettingsActions'

const t = copy.settings
const KEY = 'book'

interface Props {
  book: Book
  members: Member[]
  actions: SettingsActions
}

/** 归档 / 取消归档. Anyone can do either; it is undoable. */
export function ArchiveSection({ book, members, actions }: Props) {
  const kind = book.archived ? 'unarchive' : 'archive'
  const conflict = actions.conflict?.key === KEY ? actions.conflict : null
  return (
    <section aria-labelledby="archive-h" className="flex flex-col gap-3 px-page pt-7">
      <SectionHeading id="archive-h">{t.archive.heading}</SectionHeading>
      <p className="m-0 text-secondary text-ink-3">{t.archive.body}</p>
      <Button
        className="self-start"
        disabled={actions.pendingKey === KEY}
        onClick={() =>
          actions.run(
            { kind, book },
            { key: KEY, done: book.archived ? t.archive.unarchived : t.archive.archived, undoable: true },
          )
        }
      >
        {book.archived ? t.archive.unarchive : t.archive.archive}
      </Button>
      {conflict && <BookConflict book={book} members={members} actions={actions} />}
    </section>
  )
}

function BookConflict({ book, members, actions }: Props) {
  const current = actions.conflict?.current
  if (!current || !('title' in current)) return null
  return (
    <ConflictNotice
      by={nameOf(current.updated_by_member_id, book.me, members)}
      theirs={t.theirsName(current.title)}
      onUseTheirs={actions.useTheirs}
      onUseMine={actions.useMine}
      busy={actions.busy}
    />
  )
}

/** After a request, the book is gone at once when the answer has no pending request (one claimed account). */
function deletedNow(data: unknown): boolean {
  return Boolean(data && typeof data === 'object' && !('pending_deletion' in data && data.pending_deletion))
}

/**
 * 删除这本书: needs a second person's yes (product design §4.2); until then
 * only the person who asked can cancel it. With nobody else logged in to say
 * yes, it takes effect at once. Restorable from 我的旅书 for 7 days. The
 * answer never carries `deleted_at`, so "gone" is read from which write it was.
 */
export function DeleteSection({ book, members, actions }: Props) {
  const navigate = useNavigate()
  const [confirming, setConfirming] = useState(false)
  const pending = book.pending_deletion ?? null
  const alone = members.filter((m) => m.status === 'active' && m.claimed).length <= 1
  const busy = actions.pendingKey === 'deletion'
  const conflict = actions.conflict?.key === 'deletion'
  const gone = (deleted: boolean) => {
    setConfirming(false)
    if (deleted) void navigate(routes.home())
  }
  const mine = pending?.requested_by_member_id === book.me
  const request = () =>
    actions.run(
      { kind: 'request-deletion', book },
      {
        key: 'deletion',
        done: alone ? t.deletion.deleted : t.deletion.requested,
        onDone: (r) => gone(deletedNow(r.data)),
      },
    )
  return (
    <section aria-labelledby="delete-h" className="flex flex-col gap-3 px-page pt-7">
      <SectionHeading id="delete-h">{t.deletion.heading}</SectionHeading>
      {!pending && <p className="m-0 text-secondary text-ink-3">{alone ? t.deletion.bodyAlone : t.deletion.body}</p>}
      {!pending && (
        <Button variant="link" className="self-start text-payable" onClick={() => setConfirming(true)}>
          {t.deletion.request}
        </Button>
      )}
      {pending && (
        <div className="flex flex-col gap-2 rounded-card bg-attention-soft p-card text-secondary text-attention">
          <span>
            {mine
              ? t.deletion.pendingMine
              : t.deletion.pending(nameOf(pending.requested_by_member_id, book.me, members))}
          </span>
          <div className="flex flex-wrap gap-2">
            {!mine && (
              <Button
                variant="accent"
                disabled={busy}
                onClick={() =>
                  actions.run(
                    { kind: 'approve-deletion', book },
                    { key: 'deletion', done: t.deletion.deleted, onDone: () => gone(true) },
                  )
                }
              >
                {t.deletion.approve}
              </Button>
            )}
            {mine && (
              <Button
                disabled={busy}
                onClick={() =>
                  actions.run({ kind: 'cancel-deletion', book }, { key: 'deletion', done: t.deletion.cancelled })
                }
              >
                {t.deletion.cancel}
              </Button>
            )}
          </div>
        </div>
      )}
      {conflict && <BookConflict book={book} members={members} actions={actions} />}
      {confirming && (
        <ConfirmSheet
          title={t.deletion.confirmTitle(book.title)}
          body={alone ? t.deletion.bodyAlone : t.deletion.body}
          confirm={alone ? t.deletion.confirmAlone : t.deletion.confirm}
          busy={busy}
          onClose={() => setConfirming(false)}
          onConfirm={request}
        />
      )}
    </section>
  )
}
