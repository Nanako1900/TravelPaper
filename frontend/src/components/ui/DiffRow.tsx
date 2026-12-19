import type { ReactNode } from 'react'
import type { CompareKind } from '@/api/types'
import { copy } from '@/copy'
import { cn } from '@/lib/cn'
import { Button } from './Button'
import { StatusTag, type StatusTone } from './StatusTag'

export interface DiffField {
  label: ReactNode
  before: ReactNode
  after: ReactNode
}

interface DiffRowProps {
  kind: CompareKind
  title: ReactNode
  /** Only for `modify`: the fields that changed, old → new. */
  fields?: DiffField[]
  /** Who changed it. */
  by: string
  viaAi: boolean
  onRestore?: () => void
  restoreLabel?: string
}

const kindTag: Record<CompareKind, { tone: StatusTone; text: string }> = {
  add: { tone: 'done', text: copy.ui.diff.add },
  remove: { tone: 'removed', text: copy.ui.diff.remove },
  modify: { tone: 'accent', text: copy.ui.diff.modify },
}

/**
 * One line of a comparison (ui.md §6 对比的一行). The kind is spelled out with a
 * symbol and a word, removed titles are struck through, and "经 AI" is text.
 */
export function DiffRow({
  kind,
  title,
  fields = [],
  by,
  viaAi,
  onRestore,
  restoreLabel = copy.ui.diff.restore,
}: DiffRowProps) {
  const tag = kindTag[kind]
  return (
    <div className="flex items-center gap-2.5 border-b border-divider py-3 last:border-b-0">
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <StatusTag tone={tag.tone} className="self-start py-0.5">
          {tag.text}
        </StatusTag>
        <span className={cn('text-body font-semibold', kind === 'remove' && 'line-through')}>{title}</span>
        {kind === 'modify' &&
          fields.map((f, i) => (
            <span key={i} className="tabular text-secondary text-ink-2">
              {f.label}
              {copy.ui.diff.colon}
              {f.before} {copy.ui.diff.arrow} {f.after}
            </span>
          ))}
        <span className="text-label text-ink-3">{copy.ui.diff.by(by, viaAi)}</span>
      </div>
      {onRestore && (
        <Button className="text-secondary font-medium" onClick={onRestore}>
          {restoreLabel}
        </Button>
      )}
    </div>
  )
}
