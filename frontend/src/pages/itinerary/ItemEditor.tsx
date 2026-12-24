import { zodResolver } from '@hookform/resolvers/zod'
import { useEffect, useId, useState } from 'react'
import { useForm } from 'react-hook-form'
import type { Item, Member } from '@/api/types'
import { Button, ConflictNotice, FormFields } from '@/components/ui'
import { copy } from '@/copy'
import { Attachments } from '@/features/attachments'
import { ItemPhoto } from '@/features/photos'
import { formatItemTime } from '@/lib/time'
import { ItemFormFields } from './ItemFormFields'
import { ItemMoveControls } from './ItemMoveControls'
import { diffItem, itemSchema, sameContent, toFormValues, toItemFields, type ItemFormValues } from './itemForm'
import type { ItemActions, ItemConflict } from './useItemActions'

const t = copy.itinerary.editor

export interface ItemEditorProps {
  /** From the page: what follows a write is its business. */
  actions: ItemActions
  me: string
  members: Member[]
  readOnly: boolean
  /** null = a new item on `date`. */
  item: Item | null
  date: string
  dayItems: Item[]
  dates: string[]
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

/**
 * The item editor (product design §5.8), the second step after the item's detail
 * (README "Item detail"): in a bottom sheet on phones, in the right column on wide screens.
 * 记这一项的花费 is on the detail.
 */
export function ItemEditor(props: ItemEditorProps) {
  const { actions, me, members, readOnly, item, date, dayItems, dates } = props
  const formId = useId()
  const active = members.filter((m) => m.status === 'active')
  const activeIds = active.map((m) => m.id)
  // The item and the values the form was filled with. `item` moves on when the day is read again behind the
  // form: what I changed is measured against these, and the version is the one I saw. A newer version that
  // says the same (I moved it, or added a file) is as good as seen.
  const [seen, setSeen] = useState(() => ({ item, values: toFormValues(item, activeIds) }))
  if (item && seen.item && item.version > seen.item.version && sameContent(item, seen.item)) setSeen({ ...seen, item })
  const form = useForm<ItemFormValues>({ resolver: zodResolver(itemSchema), defaultValues: seen.values })

  const { leave } = actions
  useEffect(() => leave, [leave])

  /** Read from the form each time, so what I typed after a conflict goes too. */
  const save = (on: Item | null) =>
    form.handleSubmit((values) => {
      const mine = toItemFields(values, activeIds)
      if (on) actions.save(on, diffItem(on, mine, toItemFields(seen.values, activeIds)))
      else actions.add({ ...mine, date })
    })()

  const pickTheirs = (theirs: Item) => {
    const values = toFormValues(theirs, activeIds)
    setSeen({ item: theirs, values })
    form.reset(values)
    actions.useTheirs()
  }
  const c = actions.conflict

  return (
    <div className="flex flex-col gap-4">
      {c && (
        <ConflictNotice
          by={conflictBy(c, me, members)}
          theirs={theirsText(c.theirs)}
          onUseTheirs={() => pickTheirs(c.theirs)}
          onUseMine={() => (c.kind === 'save' ? void save(c.theirs) : c.again())}
          mineLabel={MINE_LABEL[c.kind]}
          busy={actions.busy}
        />
      )}
      <form
        id={formId}
        noValidate
        onSubmit={(e) => {
          e.preventDefault()
          void save(seen.item)
        }}
      >
        <FormFields saving={actions.saving} disabled={readOnly} className="flex flex-col gap-4">
          <ItemFormFields form={form} members={active} />
        </FormFields>
      </form>
      {item && <ItemPhoto item={item} readOnly={readOnly} />}
      {item && (
        <Attachments target={{ type: 'item', id: item.id }} attachmentIds={item.attachment_ids} readOnly={readOnly} />
      )}
      {item && !readOnly && (
        <ItemMoveControls
          item={item}
          dayItems={dayItems}
          dates={dates}
          busy={actions.busy}
          moving={actions.moving}
          onMove={(target) => actions.moveTo(item, target)}
          onMoveToDay={(d) => actions.moveToDay(item, d)}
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
          {seen.item && (
            <Button
              className="text-removed"
              disabled={actions.busy}
              busy={actions.removing}
              onClick={() => seen.item && actions.remove(seen.item)}
            >
              {t.delete}
            </Button>
          )}
        </div>
      )}
    </div>
  )
}
