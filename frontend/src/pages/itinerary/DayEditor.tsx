import { zodResolver } from '@hookform/resolvers/zod'
import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useId, useRef, useState } from 'react'
import { useForm } from 'react-hook-form'
import { z } from 'zod'
import { useRevertChangeSet } from '@/api/changes'
import { putDayInCache, usePatchDay, type DayPatch } from '@/api/days'
import { isApiError } from '@/api/errors'
import type { DaySummary, Member } from '@/api/types'
import { BottomSheet, Button, ConflictNotice, Field, FormFields, inputClass, useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { errorText, isConflict } from '@/lib/errors'
import { revertMessage } from '@/features/changes/revertMessage'

const t = copy.itinerary.dayEditor

const schema = z.object({
  city: z.string().trim().max(40, t.cityTooLong),
  title: z.string().trim().max(80, t.titleTooLong),
})
type Values = z.infer<typeof schema>

const toValues = (day: DaySummary): Values => ({ city: day.city ?? '', title: day.title ?? '' })

/** Only what I changed since `seen`, so what someone else changed meanwhile stays. A cleared field is null. */
function changed(seen: DaySummary, v: Values): DayPatch {
  const old = toValues(seen)
  const patch: DayPatch = {}
  if (v.city !== old.city.trim()) patch.city = v.city || null
  if (v.title !== old.title.trim()) patch.title = v.title || null
  return patch
}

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
  const [theirs, setTheirs] = useState<DaySummary | null>(null)
  // The day as the form was filled from it. It stays while the sheet is open, even when the day is read
  // again behind it: what I changed is measured against this, and its version is the one I saw.
  const [seen, setSeen] = useState(day)
  if (!open && seen !== day) setSeen(day)
  const form = useForm<Values>({ resolver: zodResolver(schema), values: toValues(seen) })

  // Counts the times the sheet was closed or the page left: an answer that comes later is not for the sheet
  // opened since.
  const closings = useRef(0)
  useEffect(
    () => () => {
      closings.current += 1
    },
    [],
  )
  const close = () => {
    closings.current += 1
    setTheirs(null)
    patch.reset()
    onClose()
  }

  const send = (on: DaySummary, body: DayPatch) => {
    const from = closings.current
    const here = () => closings.current === from
    setTheirs(null)
    if (Object.keys(body).length === 0) {
      // After a conflict `on` is what is stored now: show that from here on.
      putDayInCache(qc, bookId, on)
      toast.show({ message: copy.itinerary.editor.noChange })
      close()
      return
    }
    // mutateAsync, not mutate: mutate's per-call callbacks only run for the latest call.
    patch.mutateAsync({ day: on, patch: body }).then(
      ({ changeSetId }) => {
        if (here()) close()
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
      (err: unknown) => {
        const current = isApiError(err) ? (err.details.current as DaySummary | undefined) : undefined
        if (!isConflict(err) || !current) toast.show({ message: errorText(err) })
        else if (here()) setTheirs(current)
        else {
          putDayInCache(qc, bookId, current)
          toast.show({ message: copy.error.conflictLate })
        }
      },
    )
  }

  /** Read from the form each time, so what I typed after a conflict goes too. */
  const save = (on: DaySummary) => form.handleSubmit((v) => send(on, changed(seen, v)))()
  const pickTheirs = (current: DaySummary) => {
    putDayInCache(qc, bookId, current)
    setSeen(current)
    form.reset(toValues(current))
    setTheirs(null)
  }
  const by = theirs?.updated_by_member_id
  const byName = by ? (by === me ? copy.common.you : members.find((m) => m.id === by)?.name) : null
  const err = form.formState.errors

  return (
    <BottomSheet
      open={open}
      onClose={close}
      title={t.title}
      footer={
        <Button type="submit" form={formId} variant="primary" block busy={patch.isPending}>
          {copy.common.save}
        </Button>
      }
    >
      <form
        id={formId}
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault()
          void save(seen)
        }}
      >
        {theirs && (
          <ConflictNotice
            by={byName}
            theirs={t.theirs(theirs.city, theirs.title)}
            onUseTheirs={() => pickTheirs(theirs)}
            onUseMine={() => void save(theirs)}
            busy={patch.isPending}
          />
        )}
        <FormFields saving={patch.isPending} className="flex flex-col gap-4">
          <Field label={t.city} hint={t.cityHint} error={err.city?.message}>
            {(f) => <input {...f} autoComplete="off" className={inputClass} {...form.register('city')} />}
          </Field>
          <Field label={t.dayTitle} hint={t.dayTitleHint} error={err.title?.message}>
            {(f) => <input {...f} autoComplete="off" className={inputClass} {...form.register('title')} />}
          </Field>
        </FormFields>
      </form>
    </BottomSheet>
  )
}
