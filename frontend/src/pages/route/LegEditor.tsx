import { zodResolver } from '@hookform/resolvers/zod'
import { useId } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import type { Leg, Member } from '@/api/types'
import { Button, ConflictNotice } from '@/components/ui'
import { copy } from '@/copy'
import { Choice, Field, Group } from '@/pages/itinerary/formParts'
import { inputClass, textareaClass } from '@/pages/itinerary/formStyles'
import { LEG_MODES, legSchema, toLegUpsert, toLegValues, type LegFormValues } from './legForm'
import type { Gap } from './routeSequence'
import type { LegActions } from './useLegActions'

const t = copy.route.legEditor

interface Props {
  actions: LegActions
  gap: Gap
  date: string
  currency: string
  me: string
  members: Member[]
}

function byName(leg: Leg, me: string, members: Member[]): string | null {
  const id = (leg as Leg & { updated_by_member_id?: string | null }).updated_by_member_id
  if (!id) return null
  return id === me ? copy.common.you : (members.find((m) => m.id === id)?.name ?? null)
}

/** Mode, minutes, cost (per person or total), note — saved with PUT /legs. */
export function LegEditor({ actions, gap, date, currency, me, members }: Props) {
  const formId = useId()
  const cur = gap.leg?.cost?.currency ?? currency
  const form = useForm<LegFormValues>({ resolver: zodResolver(legSchema), defaultValues: toLegValues(gap.leg) })
  const { register, control, formState, setError } = form
  const err = formState.errors
  const scope = useWatch({ control, name: 'costScope' })

  const submit = form.handleSubmit((v) => {
    const body = toLegUpsert(v, gap, date, cur)
    if (!body) setError('cost', { message: t.costInvalid })
    else actions.save(body, gap.leg)
  })

  const pickTheirs = () => {
    if (actions.conflict) form.reset(toLegValues(actions.conflict.theirs))
    actions.useTheirs()
  }

  const c = actions.conflict
  return (
    <div className="flex flex-col gap-4">
      {c && (
        <ConflictNotice
          by={byName(c.theirs, me, members)}
          theirs={t.theirs(copy.ui.leg.modes[c.theirs.mode], c.theirs.minutes)}
          onUseTheirs={pickTheirs}
          onUseMine={actions.useMine}
          mineLabel={c.kind === 'delete' ? copy.itinerary.editor.deleteAnyway : undefined}
          busy={actions.busy}
        />
      )}
      <form id={formId} noValidate className="flex flex-col gap-4" onSubmit={(e) => void submit(e)}>
        <Field label={t.mode}>
          {(f) => (
            <select id={f.id} className={inputClass} {...register('mode')}>
              {LEG_MODES.map((m) => (
                <option key={m} value={m}>
                  {copy.ui.leg.modes[m]}
                </option>
              ))}
            </select>
          )}
        </Field>
        <Field label={t.minutes} error={err.minutes?.message}>
          {(f) => (
            <input
              id={f.id}
              inputMode="numeric"
              autoComplete="off"
              aria-invalid={f.invalid}
              aria-describedby={f.describedBy}
              className={inputClass}
              {...register('minutes')}
            />
          )}
        </Field>
        <Field label={t.cost(cur)} error={err.cost?.message}>
          {(f) => (
            <input
              id={f.id}
              inputMode="decimal"
              autoComplete="off"
              aria-invalid={f.invalid}
              aria-describedby={f.describedBy}
              className={inputClass}
              {...register('cost')}
            />
          )}
        </Field>
        <Group legend={t.costScope}>
          <div className="flex gap-2">
            <Choice
              type="radio"
              value="person"
              checked={scope === 'person'}
              label={t.perPerson}
              {...register('costScope')}
            />
            <Choice type="radio" value="total" checked={scope === 'total'} label={t.total} {...register('costScope')} />
          </div>
        </Group>
        <Field label={t.note} hint={t.noteHint} error={err.note?.message}>
          {(f) => (
            <textarea
              id={f.id}
              rows={2}
              aria-invalid={f.invalid}
              aria-describedby={f.describedBy}
              className={textareaClass}
              {...register('note')}
            />
          )}
        </Field>
      </form>
      <div className="flex gap-2">
        <Button type="submit" form={formId} variant="primary" className="flex-1" disabled={actions.busy}>
          {t.save}
        </Button>
        {gap.leg && (
          <Button className="text-removed" disabled={actions.busy} onClick={() => gap.leg && actions.remove(gap.leg)}>
            {t.delete}
          </Button>
        )}
      </div>
    </div>
  )
}
