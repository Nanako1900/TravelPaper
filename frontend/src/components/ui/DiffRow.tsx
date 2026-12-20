import type { ReactNode } from 'react'
import type { CompareEntryKind } from '@/api/history.types'
import { copy } from '@/copy'
import { cn } from '@/lib/cn'
import { Button } from './Button'
import { StatusTag, type StatusTone } from './StatusTag'

/** A comparison's kinds (data-model.md Compare) plus `move` from change-set operations. */
export type DiffKind = CompareEntryKind

export interface DiffField {
  /** React key; defaults to the index. */
  key?: string
  label: ReactNode
  before: ReactNode
  after: ReactNode
}

interface DiffRowProps {
  kind: DiffKind
  title: ReactNode
  /** What sort of thing it is, shown before the title ("日程 · "). */
  context?: ReactNode
  /** For `modify` and `move`: the fields that changed, old → new. */
  fields?: DiffField[]
  /** Who changed it. Leave out when the list already says (e.g. inside one change set). */
  by?: string
  viaAi?: boolean
  /** More status tags after the kind, e.g. 已撤回. */
  tags?: ReactNode
  /** A line under the row, e.g. why it was skipped. */
  note?: ReactNode
  /** Makes the row selectable with a 44px checkbox in front. */
  select?: { checked: boolean; onChange: () => void; label: string }
  onRestore?: () => void
  restoreLabel?: string
  /** A restore is on the way: 恢复 is disabled. */
  restoreDisabled?: boolean
}

const kindTag: Record<DiffKind, { tone: StatusTone; text: string }> = {
  add: { tone: 'done', text: copy.ui.diff.add },
  remove: { tone: 'removed', text: copy.ui.diff.remove },
  modify: { tone: 'accent', text: copy.ui.diff.modify },
  move: { tone: 'neutral', text: copy.ui.diff.move },
}

/**
 * One line of a comparison or of a change set (ui.md §6 对比的一行). The kind is
 * spelled out with a symbol and a word, removed titles are struck through, and
 * "经 AI" is text. Render inside <DiffList>.
 */
export function DiffRow({
  kind,
  title,
  context,
  fields = [],
  by,
  viaAi = false,
  tags,
  note,
  select,
  onRestore,
  restoreLabel = copy.ui.diff.restore,
  restoreDisabled = false,
}: DiffRowProps) {
  const tag = kindTag[kind]
  return (
    <li className="flex items-start gap-2.5 border-t border-divider py-3">
      {select && (
        <label className="-ml-2 flex h-target w-target flex-none cursor-pointer items-center justify-center">
          <input
            type="checkbox"
            className="h-[18px] w-[18px] accent-accent"
            aria-label={select.label}
            checked={select.checked}
            onChange={select.onChange}
          />
        </label>
      )}
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <span className="flex flex-wrap items-center gap-1.5">
          <StatusTag tone={tag.tone} className="py-0.5">
            {tag.text}
          </StatusTag>
          {tags}
        </span>
        <span className={cn('text-body font-semibold', kind === 'remove' && 'line-through')}>
          {context && (
            <span className="font-normal text-ink-3">
              {context}
              {copy.ui.diff.contextSeparator}
            </span>
          )}
          {title}
        </span>
        {(kind === 'modify' || kind === 'move') &&
          fields.map((f, i) => (
            <span key={f.key ?? i} className="tabular text-secondary text-ink-2">
              {f.label}
              {copy.ui.diff.colon}
              {f.before} {copy.ui.diff.arrow} {f.after}
            </span>
          ))}
        {by && <span className="text-label text-ink-3">{copy.ui.diff.by(by, viaAi)}</span>}
        {note}
      </div>
      {onRestore && (
        <Button className="text-secondary font-medium" disabled={restoreDisabled} onClick={onRestore}>
          {restoreLabel}
        </Button>
      )}
    </li>
  )
}

/** The list a set of <DiffRow>s sits in. */
export function DiffList({ id, children }: { id?: string; children: ReactNode }) {
  return (
    <ul id={id} className="m-0 flex list-none flex-col p-0">
      {children}
    </ul>
  )
}
