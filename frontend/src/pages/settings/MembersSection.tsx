import { zodResolver } from '@hookform/resolvers/zod'
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useNavigate } from 'react-router'
import type { Book, Member } from '@/api/types'
import { routes } from '@/app/paths'
import { Button, ConflictNotice, Field, inputClass, MemberAvatar, SectionHeading, StatusTag } from '@/components/ui'
import { copy } from '@/copy'
import { activeInOrder, nameOf } from '@/features/ledger/people'
import { ConfirmSheet, RenameSheet, UnsettledNote } from './MemberSheets'
import { nameSchema, type NameValues } from './nameSchema'
import type { SettingsActions } from './useSettingsActions'

const t = copy.settings.members

type Sheet = { kind: 'rename' | 'remove' | 'leave'; member: Member } | null

interface Props {
  book: Book
  members: Member[]
  actions: SettingsActions
}

/**
 * The backend's rule today (companions.go): only claimed accounts count, the
 * target not counted, and at least 2 must remain to say yes. Unclaimed names
 * count for nothing, so in a book with one account no name can be removed yet.
 * PM asked for unclaimed names to be removable without a yes; when the backend
 * does that, this is where it changes.
 */
function removable(active: Member[], target: Member): boolean {
  const voters = active.filter((m) => m.claimed).length
  return voters - (target.claimed ? 1 : 0) >= 2
}

/** 同行人: add a name, rename, remove with a second person's yes, leave (product design §4.1, §4.2). */
export function MembersSection({ book, members, actions }: Props) {
  const navigate = useNavigate()
  const [sheet, setSheet] = useState<Sheet>(null)
  const active = activeInOrder(members)
  const gone = members.filter((m) => m.status !== 'active')
  const close = () => setSheet(null)
  const ro = book.archived

  const confirmSheet = () => {
    if (!sheet || sheet.kind === 'rename') return null
    const m = sheet.member
    if (sheet.kind === 'leave') {
      const onDone = () => void navigate(routes.home())
      return (
        <ConfirmSheet
          title={t.leaveTitle}
          body={t.leaveBody}
          confirm={t.leaveConfirm}
          busy={actions.busy}
          onClose={close}
          onConfirm={() =>
            actions.run({ kind: 'leave', member: m }, { key: `member:${m.id}`, done: t.leftToast, onDone })
          }
        >
          <UnsettledNote book={book} />
        </ConfirmSheet>
      )
    }
    return (
      <ConfirmSheet
        title={t.removeTitle(m.name)}
        body={t.removeBody}
        confirm={t.removeConfirm}
        busy={actions.busy}
        onClose={close}
        onConfirm={() =>
          actions.run(
            { kind: 'request-removal', member: m },
            { key: `member:${m.id}`, done: t.removeRequested, onDone: close },
          )
        }
      />
    )
  }

  return (
    <section aria-labelledby="members-h" className="flex flex-col gap-3 px-page pt-7">
      <SectionHeading id="members-h">{t.heading}</SectionHeading>
      <p className="m-0 text-secondary text-ink-3">{t.intro}</p>
      <ul className="m-0 flex list-none flex-col rounded-card border border-line bg-surface p-0">
        {active.map((m) => (
          <MemberRow
            key={m.id}
            book={book}
            members={members}
            member={m}
            canRemove={removable(active, m)}
            actions={actions}
            onSheet={setSheet}
          />
        ))}
      </ul>
      {!ro && active.some((m) => m.id !== book.me && !removable(active, m)) && (
        <p id="members-only-two" className="m-0 text-label text-ink-3">
          {t.onlyTwo}
        </p>
      )}
      {!ro && <AddMember actions={actions} />}
      {gone.length > 0 && (
        <div className="flex flex-col gap-1">
          <h3 className="m-0 text-secondary font-semibold text-ink-2">{t.gone}</h3>
          <ul className="m-0 flex list-none flex-col gap-1 p-0 text-secondary text-ink-3">
            {gone.map((m) => (
              <li key={m.id}>
                {m.name} · {m.status === 'left' ? t.left : t.removed}
              </li>
            ))}
          </ul>
        </div>
      )}
      {sheet?.kind === 'rename' && (
        <RenameSheet
          member={sheet.member}
          busy={actions.busy}
          onClose={close}
          onSave={(name) =>
            actions.run(
              { kind: 'rename-member', member: sheet.member, name },
              { key: `member:${sheet.member.id}`, done: t.renamed, undoable: true, onDone: close },
            )
          }
        />
      )}
      {confirmSheet()}
    </section>
  )
}

interface RowProps extends Props {
  member: Member
  canRemove: boolean
  onSheet: (s: Sheet) => void
}

function MemberRow({ book, members, member: m, canRemove, actions, onSheet }: RowProps) {
  const me = m.id === book.me
  const key = `member:${m.id}`
  const busy = actions.pendingKey === key
  const conflict = actions.conflict?.key === key ? actions.conflict : null
  const pending = m.pending_removal ?? null
  const by = pending ? nameOf(pending.requested_by_member_id, book.me, members) : ''
  const mine = pending?.requested_by_member_id === book.me
  const ro = book.archived
  return (
    <li className="flex flex-col gap-2 border-b border-divider px-4 py-3 last:border-b-0">
      <div className="flex items-center gap-3">
        <MemberAvatar member={m} />
        <div className="flex min-w-0 flex-1 flex-wrap items-center gap-1.5">
          <span className="text-body font-semibold">{m.name}</span>
          {me && <StatusTag tone="accent">{t.you}</StatusTag>}
          {!m.claimed && <StatusTag tone="neutral">{t.unclaimed}</StatusTag>}
          {pending && <StatusTag tone="attention">{t.pendingTag}</StatusTag>}
        </div>
        {!ro && (
          <div className="flex flex-none gap-1">
            <Button
              variant="link"
              className="px-2"
              aria-label={t.renameFor(m.name)}
              onClick={() => onSheet({ kind: 'rename', member: m })}
            >
              {t.rename}
            </Button>
            {me && (
              <Button variant="link" className="px-2" onClick={() => onSheet({ kind: 'leave', member: m })}>
                {t.leave}
              </Button>
            )}
            {!me && !pending && (
              <Button
                variant="link"
                className="px-2"
                disabled={!canRemove}
                aria-describedby={canRemove ? undefined : 'members-only-two'}
                aria-label={t.removeFor(m.name)}
                onClick={() => onSheet({ kind: 'remove', member: m })}
              >
                {t.remove}
              </Button>
            )}
          </div>
        )}
      </div>
      {pending && (
        <div className="flex flex-col gap-2 rounded-control bg-attention-faint p-3 text-secondary text-attention">
          <span>{mine ? t.pendingMine(m.name) : me ? t.pendingAboutMe(by) : t.pending(by, m.name)}</span>
          {!ro && (
            <div className="flex gap-2">
              {!mine && !me && (
                <Button
                  variant="accent"
                  disabled={busy}
                  onClick={() => actions.run({ kind: 'approve-removal', member: m }, { key, done: t.approved })}
                >
                  {t.approve}
                </Button>
              )}
              {mine && (
                <Button
                  disabled={busy}
                  onClick={() => actions.run({ kind: 'cancel-removal', member: m }, { key, done: t.cancelled })}
                >
                  {t.cancel}
                </Button>
              )}
            </div>
          )}
        </div>
      )}
      {conflict && 'name' in conflict.current && (
        <ConflictNotice
          by={nameOf(conflict.current.updated_by_member_id, book.me, members)}
          theirs={copy.settings.theirsName(conflict.current.name)}
          onUseTheirs={actions.useTheirs}
          onUseMine={actions.useMine}
          busy={actions.busy}
        />
      )}
    </li>
  )
}

function AddMember({ actions }: { actions: SettingsActions }) {
  const form = useForm<NameValues>({ resolver: zodResolver(nameSchema), defaultValues: { name: '' } })
  const submit = form.handleSubmit(({ name }) =>
    actions.run(
      { kind: 'add-member', name },
      { key: 'add-member', done: t.added, undoable: true, onDone: () => form.reset() },
    ),
  )
  return (
    <form noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-2">
      <Field label={t.addLabel} hint={t.addHint} error={form.formState.errors.name?.message}>
        {(f) => <input {...f} className={inputClass} {...form.register('name')} />}
      </Field>
      <Button type="submit" disabled={actions.pendingKey === 'add-member'} className="self-start">
        {t.add}
      </Button>
    </form>
  )
}
