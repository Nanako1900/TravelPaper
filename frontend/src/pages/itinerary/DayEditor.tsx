import { zodResolver } from '@hookform/resolvers/zod'
import { useQueryClient } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { useForm } from 'react-hook-form'
import { z } from 'zod'
import { useRevertChangeSet } from '@/api/changes'
import { putDayInCache, usePatchDay, type DayPatch } from '@/api/days'
import { isApiError } from '@/api/errors'
import type { DaySummary, Member } from '@/api/types'
import { BottomSheet, Button, ConflictNotice, useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { errorText, isConflict } from '@/lib/errors'
import { Field } from './formParts'
import { inputClass } from './formStyles'
import { revertMessage } from '@/features/changes/revertMessage'

const t = copy.itinerary.dayEditor

const schema = z.object({
  city: z.string().trim().max(40, t.cityTooLong),
  title: z.string().trim().max(80, t.titleTooLong),
})
type Values = z.infer<typeof schema>

const toValues = (day: DaySummary): Values => ({ city: day.city ?? '', title: day.title ?? '' })

interface Props {
  bookId: string
  day: DaySummary
  me: string
  members: Member[]
  open: boolean
  onClose: () => void
}

/** "改这一天": city and title, PATCH /days/{date} with the day's version. */
export function DayEditor({ bookId, day, me, members, open, onClose }: Props) {
  const formId = useId()
  const qc = useQueryClient()
  const toast = useUndoToast()
  const patch = usePatchDay(bookId)
  const revert = useRevertChangeSet(bookId)
  const [theirs, setTheirs] = useState<{ day: DaySummary; patch: DayPatch } | null>(null)
  const form = useForm<Values>({ resolver: zodResolver(schema), values: toValues(day) })

  const send = (base: DaySummary, body: DayPatch) => {
    setTheirs(null)
    patch.mutate(
      { day: base, patch: body },
      {
        onSuccess: ({ changeSetId }) => {
          onClose()
          toast.show({
            message: t.saved,
            onUndo: changeSetId
              ? () =>
                  revert.mutate(changeSetId, {
                    onSuccess: (res) => toast.show({ message: revertMessage(res) }),
                    onError: (err) => toast.show({ message: errorText(err) }),
                  })
              : undefined,
          })
        },
        onError: (err) => {
          const current = isApiError(err) ? (err.details.current as DaySummary | undefined) : undefined
          if (isConflict(err) && current) setTheirs({ day: current, patch: body })
          else toast.show({ message: errorText(err) })
        },
      },
    )
  }

  const submit = form.handleSubmit((v) => send(day, { city: v.city || null, title: v.title || null }))
  const by = theirs?.day.updated_by_member_id
  const byName = by ? (by === me ? copy.common.you : members.find((m) => m.id === by)?.name) : null
  const err = form.formState.errors

  return (
    <BottomSheet
      open={open}
      onClose={onClose}
      title={t.title}
      footer={
        <Button type="submit" form={formId} variant="primary" block disabled={patch.isPending}>
          {copy.common.save}
        </Button>
      }
    >
      <form id={formId} noValidate className="flex flex-col gap-4" onSubmit={(e) => void submit(e)}>
        {theirs && (
          <ConflictNotice
            by={byName}
            theirs={t.theirs(theirs.day.city, theirs.day.title)}
            onUseTheirs={() => {
              putDayInCache(qc, bookId, theirs.day)
              setTheirs(null)
            }}
            onUseMine={() => send(theirs.day, theirs.patch)}
            busy={patch.isPending}
          />
        )}
        <Field label={t.city} hint={t.cityHint} error={err.city?.message}>
          {(f) => (
            <input
              id={f.id}
              autoComplete="off"
              aria-invalid={f.invalid}
              aria-describedby={f.describedBy}
              className={inputClass}
              {...form.register('city')}
            />
          )}
        </Field>
        <Field label={t.dayTitle} hint={t.dayTitleHint} error={err.title?.message}>
          {(f) => (
            <input
              id={f.id}
              autoComplete="off"
              aria-invalid={f.invalid}
              aria-describedby={f.describedBy}
              className={inputClass}
              {...form.register('title')}
            />
          )}
        </Field>
      </form>
    </BottomSheet>
  )
}
