import { zodResolver } from '@hookform/resolvers/zod'
import { useId, useState } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import type { Leg, Member } from '@/api/types'
import {
  Button,
  Choice,
  ConflictNotice,
  Field,
  FieldGroup,
  FormFields,
  inputClass,
  textareaClass,
} from '@/components/ui'
import { copy } from '@/copy'
import { LEG_MODES, legSchema, onlyMine, toLegUpsert, toLegValues, type LegFormValues } from './legForm'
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
  const id = leg.updated_by_member_id
  return id === me ? copy.common.you : (members.find((m) => m.id === id)?.name ?? null)
}

/** Mode, minutes, cost (per person or total), note — saved with PUT /legs. */
export function LegEditor({ actions, gap, date, currency, me, members }: Props) {
  const formId = useId()
  // The leg as the form was filled from it. `gap.leg` moves on when the day is read again behind the
  // sheet: what I changed is measured against this, and its version is the one I saw.
  const [seen, setSeen] = useState(gap.leg)
  const cur = seen?.cost?.currency ?? currency
  const form = useForm<LegFormValues>({ resolver: zodResolver(legSchema), defaultValues: toLegValues(seen) })
  const { register, control, formState, setError } = form
  const err = formState.errors
  const scope = useWatch({ control, name: 'costScope' })

  /** Read from the form each time, so what I typed after a conflict goes too. */
  const save = (on: Leg | null) =>
    form.handleSubmit((v) => {
      const mine = toLegUpsert(v, gap, date, cur)
      if (!mine) setError('cost', { message: t.costInvalid })
      else actions.save(on ? onlyMine(mine, seen, gap, on) : mine, on)
    })()

  const pickTheirs = (theirs: Leg) => {
    setSeen(theirs)
    form.reset(toLegValues(theirs))
    actions.useTheirs()
  }

  const c = actions.conflict
  return (
    <div className="flex flex-col gap-4">
      {c && (
        <ConflictNotice
          by={byName(c.theirs, me, members)}
          theirs={t.theirs(copy.ui.leg.modes[c.theirs.mode], c.theirs.minutes)}
          onUseTheirs={() => pickTheirs(c.theirs)}
          onUseMine={() => (c.kind === 'delete' ? actions.remove(c.theirs) : void save(c.theirs))}
          mineLabel={c.kind === 'delete' ? copy.itinerary.editor.deleteAnyway : undefined}
          busy={actions.busy}
        />
      )}
      <form
        id={formId}
        noValidate
        onSubmit={(e) => {
          e.preventDefault()
          void save(seen)
        }}
      >
        <FormFields saving={actions.saving} className="flex flex-col gap-4">
          <Field label={t.mode}>
            {(f) => (
              <select {...f} className={inputClass} {...register('mode')}>
                {LEG_MODES.map((m) => (
                  <option key={m} value={m}>
                    {copy.ui.leg.modes[m]}
                  </option>
                ))}
              </select>
            )}
          </Field>
          <Field label={t.line} hint={t.lineHint} error={err.line?.message}>
            {(f) => <input {...f} autoComplete="off" className={inputClass} {...register('line')} />}
          </Field>
          <Field label={t.minutes} error={err.minutes?.message}>
            {(f) => (
              <input {...f} inputMode="numeric" autoComplete="off" className={inputClass} {...register('minutes')} />
            )}
          </Field>
          <Field label={t.cost(cur)} error={err.cost?.message}>
            {(f) => (
              <input {...f} inputMode="decimal" autoComplete="off" className={inputClass} {...register('cost')} />
            )}
          </Field>
          <FieldGroup legend={t.costScope}>
            <div className="flex gap-2">
              <Choice
                type="radio"
                value="person"
                checked={scope === 'person'}
                label={t.perPerson}
                {...register('costScope')}
              />
              <Choice
                type="radio"
                value="total"
                checked={scope === 'total'}
                label={t.total}
                {...register('costScope')}
              />
            </div>
          </FieldGroup>
          <Field label={t.note} hint={t.noteHint} error={err.note?.message}>
            {(f) => <textarea {...f} rows={2} className={textareaClass} {...register('note')} />}
          </Field>
        </FormFields>
      </form>
      <div className="flex gap-2">
        <Button
          type="submit"
          form={formId}
          variant="primary"
          className="flex-1"
          disabled={actions.busy}
          busy={actions.saving}
        >
          {t.save}
        </Button>
        {seen && (
          <Button
            className="text-removed"
            disabled={actions.busy}
            busy={actions.removing}
            onClick={() => actions.remove(seen)}
          >
            {t.delete}
          </Button>
        )}
      </div>
    </div>
  )
}
