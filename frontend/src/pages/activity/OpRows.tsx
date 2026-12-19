import type { ChangeAction, ChangeOp } from '@/api/types'
import { DiffList, DiffRow, StatusTag, type DiffKind } from '@/components/ui'
import { copy } from '@/copy'
import { entityWord, fieldLabel, formatValue, opTitle, visibleFields, type People } from '@/features/changes/describe'

const t = copy.activity

const KIND: Record<ChangeAction, DiffKind> = { create: 'add', update: 'modify', delete: 'remove', move: 'move' }

interface OpRowsProps {
  id: string
  ops: ChangeOp[]
  people: People
  /** Offer a checkbox on each operation that can still be undone. */
  selectable: boolean
  selected: ReadonlySet<string>
  onToggle: (opId: string) => void
  skipped: ReadonlySet<string>
}

/** Every operation of a group as <DiffRow>s: what it touched and each changed field, old → new. */
export function OpRows({ id, ops, people, selectable, selected, onToggle, skipped }: OpRowsProps) {
  if (ops.length === 0) return <p className="m-0 text-secondary text-ink-3">{t.noOps}</p>
  return (
    <DiffList id={id}>
      {ops.map((op) => {
        const title = opTitle(op)
        return (
          <DiffRow
            key={op.id}
            kind={KIND[op.action]}
            title={title}
            context={op.title || op.entity === 'day' ? entityWord(op.entity) : undefined}
            fields={visibleFields(op).map((f) => ({
              key: f.name,
              label: fieldLabel(f.name),
              before: formatValue(f.name, f.before, people),
              after: formatValue(f.name, f.after, people),
            }))}
            tags={
              op.reverted && (
                <StatusTag tone="neutral" className="py-0.5">
                  {t.opReverted}
                </StatusTag>
              )
            }
            select={
              selectable && !op.reverted
                ? { checked: selected.has(op.id), onChange: () => onToggle(op.id), label: t.selectOp(title) }
                : undefined
            }
            note={skipped.has(op.id) && <span className="text-label font-semibold text-attention">{t.skippedOp}</span>}
          />
        )
      })}
    </DiffList>
  )
}
