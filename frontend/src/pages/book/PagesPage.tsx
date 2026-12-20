import { useState } from 'react'
import { useNavigate } from 'react-router'
import { useBook, useNamedMembers } from '@/api/books'
import { usePages } from '@/api/pages'
import type { Member, Page } from '@/api/types'
import { routes } from '@/app/paths'
import {
  Button,
  Card,
  ConflictNotice,
  EmptyState,
  ErrorState,
  LoadingRegion,
  PageHeader,
  Skeleton,
  StatusTag,
} from '@/components/ui'
import { copy } from '@/copy'
import { plainText, stripLeadingTitle } from '@/features/book/markdownParse'
import { useBookId } from '@/layouts/useBookId'
import { formatDayLabel, formatTimestamp } from '@/lib/time'
import { moveTarget, newPageInput, pagePatch, type PageValues } from './pageForm'
import { PageEditorSheet } from './PageEditorSheet'
import { usePageActions, type PageConflict } from './usePageActions'

const t = copy.book.pages

interface RowProps {
  page: Page
  pages: Page[]
  members: Member[]
  timezone: string
  canWrite: boolean
  busy: boolean
  conflict: PageConflict | null
  actions: ReturnType<typeof usePageActions>
  onEdit: () => void
}

function PageRow({ page, pages, members, timezone, canWrite, busy, conflict, actions, onEdit }: RowProps) {
  const who = members.find((m) => m.id === page.updated_by_member_id)?.name ?? copy.book.reader.untitledMember
  const up = moveTarget(pages, page.id, 'up')
  const down = moveTarget(pages, page.id, 'down')
  const pending =
    actions.pending && 'page' in actions.pending && actions.pending.page.id === page.id ? actions.pending : null
  const excerpt = plainText(stripLeadingTitle(page.body_md, page.title)).slice(0, 80)
  return (
    <li className="flex flex-col gap-2 border-b border-divider px-4 py-3.5 last:border-b-0">
      <div className="flex flex-wrap items-baseline gap-2">
        <h2 className="m-0 text-[16px] font-semibold">{page.title}</h2>
        {page.kind === 'original' && <StatusTag tone="neutral">{t.original}</StatusTag>}
        {page.pinned_date && <StatusTag tone="accent">{t.pinnedTo(formatDayLabel(page.pinned_date))}</StatusTag>}
      </div>
      {excerpt && <p className="m-0 line-clamp-2 text-secondary text-ink-2">{excerpt}</p>}
      <p className="m-0 text-label text-ink-3">{t.lastBy(who, formatTimestamp(page.updated_at, timezone))}</p>
      {conflict && (
        <ConflictNotice
          by={members.find((m) => m.id === conflict.theirs.updated_by_member_id)?.name}
          theirs={t.theirs(conflict.theirs.title)}
          onUseTheirs={actions.useTheirs}
          onUseMine={actions.useMine}
          busy={busy}
        />
      )}
      {canWrite && (
        <div className="flex flex-wrap gap-2">
          <Button aria-label={t.edit(page.title)} disabled={busy} onClick={onEdit}>
            {t.editShort}
          </Button>
          <Button
            aria-label={t.moveUp(page.title)}
            disabled={busy || up === undefined}
            busy={pending?.kind === 'move' && pending.afterPageId === up}
            onClick={() => up !== undefined && actions.run({ kind: 'move', page, afterPageId: up })}
          >
            {t.up}
          </Button>
          <Button
            aria-label={t.moveDown(page.title)}
            disabled={busy || down === undefined}
            busy={pending?.kind === 'move' && pending.afterPageId === down}
            onClick={() => down !== undefined && actions.run({ kind: 'move', page, afterPageId: down })}
          >
            {t.down}
          </Button>
          <Button
            aria-label={t.remove(page.title)}
            disabled={busy}
            busy={pending?.kind === 'delete'}
            onClick={() => actions.run({ kind: 'delete', page })}
          >
            {t.removeShort}
          </Button>
        </div>
      )}
    </li>
  )
}

function PagesSkeleton() {
  return (
    <LoadingRegion>
      <div className="flex flex-col gap-3 px-page">
        <Skeleton className="h-24 w-full rounded-card" />
        <Skeleton className="h-24 w-full rounded-card" />
      </div>
    </LoadingRegion>
  )
}

/** 自由页面 /b/:bookId/book/pages: add, edit, reorder, delete (product design §7.3). */
export function PagesPage() {
  const bookId = useBookId()
  const navigate = useNavigate()
  const overview = useBook(bookId)
  const members = useNamedMembers(bookId, overview.data?.members)
  const pages = usePages(bookId)
  const actions = usePageActions(bookId)
  const [editing, setEditing] = useState<Page | 'new' | null>(null)

  const canWrite = overview.data ? !overview.data.book.archived : false
  const list = pages.data?.items ?? []
  const save = (v: PageValues) => {
    if (editing === 'new') actions.run({ kind: 'create', input: newPageInput(v) }, () => setEditing(null))
    else if (editing) {
      const patch = pagePatch(editing, v)
      if (Object.keys(patch).length === 0) setEditing(null)
      else actions.run({ kind: 'edit', page: editing, patch }, () => setEditing(null))
    }
  }

  return (
    <div className="flex flex-col gap-4">
      <PageHeader
        title={t.title}
        backTo={routes.book(bookId)}
        action={
          canWrite && list.length > 0 ? (
            <Button variant="primary" onClick={() => setEditing('new')}>
              {t.add}
            </Button>
          ) : undefined
        }
      />
      <p className="m-0 px-page text-secondary text-ink-2">{t.intro}</p>
      {pages.error || overview.error ? (
        <div className="px-page">
          <ErrorState
            error={pages.error ?? overview.error}
            onRetry={() => Promise.all([pages.refetch(), overview.refetch()])}
          />
        </div>
      ) : !pages.data || !overview.data ? (
        <PagesSkeleton />
      ) : list.length === 0 ? (
        <div className="px-page">
          <EmptyState
            message={t.empty}
            onAskAi={canWrite ? () => void navigate(routes.connectAi()) : undefined}
            onAdd={canWrite ? () => setEditing('new') : undefined}
          />
        </div>
      ) : (
        <div className="px-page">
          <Card padding="none">
            <ul aria-label={t.listLabel} className="m-0 list-none p-0">
              {list.map((p) => (
                <PageRow
                  key={p.id}
                  page={p}
                  pages={list}
                  members={members}
                  timezone={overview.data.book.timezone}
                  canWrite={canWrite}
                  busy={actions.busy}
                  conflict={actions.conflict?.pageId === p.id ? actions.conflict : null}
                  actions={actions}
                  onEdit={() => setEditing(p)}
                />
              ))}
            </ul>
          </Card>
        </div>
      )}
      {editing && overview.data && (
        <PageEditorSheet
          page={editing === 'new' ? null : editing}
          dates={overview.data.days.map((d) => d.date)}
          busy={actions.busy}
          onSave={save}
          onClose={() => setEditing(null)}
        />
      )}
    </div>
  )
}
