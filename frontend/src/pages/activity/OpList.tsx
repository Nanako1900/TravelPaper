import type { ChangeAction, ChangeOp } from '@/api/types'
import { StatusTag, type StatusTone } from '@/components/ui'
import { copy } from '@/copy'
import { cn } from '@/lib/cn'
import { entityWord, fieldLabel, formatValue, opTitle, visibleFields, type People } from './describe'

const t = copy.activity

const actionTone: Record<ChangeAction, StatusTone> = {
  create: 'done',
  update: 'accent',
  delete: 'removed',
  move: 'neutral',
}

interface OpListProps {
  id: string
  ops: ChangeOp[]
  people: People
  /** Show a checkbox on each operation that can still be undone. */
  selectable: boolean
  selected: ReadonlySet<string>
  onToggle: (opId: string) => void
  skipped: ReadonlySet<string>
}

/**
 * Every operation of a group (ui.md §6 对比的一行, plus "移动"): the kind as symbol
 * and word, what it touched, and each changed field as old → new.
 */
export function OpList({ id, ops, people, selectable, selected, onToggle, skipped }: OpListProps) {
  if (ops.length === 0) return <p className="m-0 text-secondary text-ink-3">{t.noOps}</p>
  return (
    <ul id={id} className="m-0 flex list-none flex-col p-0">
      {ops.map((op) => {
        const title = opTitle(op)
        const canPick = selectable && !op.reverted
        return (
          <li key={op.id} className="flex items-start gap-2.5 border-t border-divider py-3">
            {canPick && (
              <label className="-ml-2 flex h-target w-target flex-none cursor-pointer items-center justify-center">
                <input
                  type="checkbox"
                  className="h-[18px] w-[18px] accent-accent"
                  aria-label={t.selectOp(title)}
                  checked={selected.has(op.id)}
                  onChange={() => onToggle(op.id)}
                />
              </label>
            )}
            <div className="flex min-w-0 flex-1 flex-col gap-1">
              <span className="flex flex-wrap items-center gap-1.5">
                <StatusTag tone={actionTone[op.action]} className="py-0.5">
                  {t.action[op.action]}
                </StatusTag>
                {op.reverted && (
                  <StatusTag tone="neutral" className="py-0.5">
                    {t.opReverted}
                  </StatusTag>
                )}
              </span>
              <span className={cn('text-body font-semibold', op.action === 'delete' && 'line-through')}>
                {op.title && <span className="font-normal text-ink-3">{entityWord(op.entity)} · </span>}
                {title}
              </span>
              {op.action !== 'create' &&
                op.action !== 'delete' &&
                visibleFields(op).map((f) => (
                  <span key={f.name} className="tabular text-secondary text-ink-2">
                    {fieldLabel(f.name)}
                    {copy.ui.diff.colon}
                    {formatValue(f.name, f.before, people)} {copy.ui.diff.arrow} {formatValue(f.name, f.after, people)}
                  </span>
                ))}
              {skipped.has(op.id) && <span className="text-label font-semibold text-attention">{t.skippedOp}</span>}
            </div>
          </li>
        )
      })}
    </ul>
  )
}
