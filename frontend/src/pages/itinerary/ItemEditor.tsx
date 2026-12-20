import { zodResolver } from '@hookform/resolvers/zod'
import { useId } from 'react'
import { useForm } from 'react-hook-form'
import type { Item, Member } from '@/api/types'
import { Button, ConflictNotice } from '@/components/ui'
import { copy } from '@/copy'
import { Attachments } from '@/features/attachments'
import { ItemPhoto } from '@/features/photos'
import { formatItemTime } from '@/lib/time'
import { ItemFormFields } from './ItemFormFields'
import { ItemMoveControls } from './ItemMoveControls'
import { itemSchema, toFormValues, toItemFields, type ItemFormValues } from './itemForm'
import type { ItemActions, ItemConflict } from './useItemActions'

const t = copy.itinerary.editor

export interface ItemEditorProps {
  /** From DayView, so writes outlive the sheet. */
  actions: ItemActions
  me: string
  members: Member[]
  readOnly: boolean
  /** null = a new item on `date`. */
  item: Item | null
  date: string
  dayItems: Item[]
  dates: string[]
  /** 记这一项的花费 (product design §6.1): opens the 记一笔 sheet with this item's title and people. */
  onRecordExpense?: (item: Item) => void
}

function theirsText(theirs: Item): string {
  const time = formatItemTime(theirs.time)
  const clock = time.secondary ? `${time.primary}–${time.secondary}` : time.primary
  return t.theirs(clock, theirs.title)
}

function conflictBy(c: ItemConflict, me: string, members: Member[]): string | null {
  const id = c.theirs.updated_by_member_id
  return id === me ? copy.common.you : (members.find((m) => m.id === id)?.name ?? null)
}

const MINE_LABEL: Record<ItemConflict['kind'], string> = {
  save: copy.error.useMine,
  delete: t.deleteAnyway,
  move: t.moveAnyway,
}

/** The item editor (product design §5.8): in a bottom sheet on phones, in the right column on wide screens. */
export function ItemEditor(props: ItemEditorProps) {
  const { actions, me, members, readOnly, item, date, dayItems, dates, onRecordExpense } = props
  const formId = useId()
  const active = members.filter((m) => m.status === 'active')
  const activeIds = active.map((m) => m.id)
  const form = useForm<ItemFormValues>({
    resolver: zodResolver(itemSchema),
    defaultValues: toFormValues(item, activeIds),
  })
  const pickTheirs = () => {
    if (actions.conflict) form.reset(toFormValues(actions.conflict.theirs, activeIds))
    actions.useTheirs()
  }

  const submit = form.handleSubmit((values) => {
    const fields = toItemFields(values, activeIds)
    if (item) actions.save(item, fields)
    else actions.add({ ...fields, date })
  })

  return (
    <div className="flex flex-col gap-4">
      {actions.conflict && (
        <ConflictNotice
          by={conflictBy(actions.conflict, me, members)}
          theirs={theirsText(actions.conflict.theirs)}
          onUseTheirs={pickTheirs}
          onUseMine={actions.useMine}
          mineLabel={MINE_LABEL[actions.conflict.kind]}
          busy={actions.busy}
        />
      )}
      <form id={formId} noValidate onSubmit={(e) => void submit(e)}>
        <fieldset disabled={readOnly} className="m-0 flex flex-col gap-4 border-0 p-0">
          <ItemFormFields form={form} members={active} />
        </fieldset>
      </form>
      {item && <ItemPhoto item={item} readOnly={readOnly} />}
      {item && (
        <Attachments target={{ type: 'item', id: item.id }} attachmentIds={item.attachment_ids} readOnly={readOnly} />
      )}
      {item && !readOnly && onRecordExpense && (
        <Button variant="accent-outline" className="self-start" onClick={() => onRecordExpense(item)}>
          {copy.ledger.entry.fromItem}
        </Button>
      )}
      {item && !readOnly && (
        <ItemMoveControls
          item={item}
          dayItems={dayItems}
          dates={dates}
          busy={actions.busy}
          moving={actions.moving}
          onMove={(target) => actions.moveTo(item, target)}
          onMoveToDay={(d) => void actions.moveToDay(item, d)}
        />
      )}
      {!readOnly && (
        <div className="sticky bottom-[calc(0px-var(--sheet-pad-b,0px))] mb-[calc(0px-var(--sheet-pad-b,0px))] flex gap-2 border-t border-divider bg-surface pt-3 pb-[calc(12px+var(--sheet-pad-b,0px))]">
          <Button
            type="submit"
            form={formId}
            variant="primary"
            className="flex-1"
            disabled={actions.busy}
            busy={actions.saving}
          >
            {item ? t.save : t.add}
          </Button>
          {item && (
            <Button
              className="text-removed"
              disabled={actions.busy}
              busy={actions.removing}
              onClick={() => actions.remove(item)}
            >
              {t.delete}
            </Button>
          )}
        </div>
      )}
    </div>
  )
}
