import { useId } from 'react'
import { useWatch, type UseFormReturn } from 'react-hook-form'
import type { Member } from '@/api/types'
import { Switch } from '@/components/ui'
import { copy } from '@/copy'
import { Choice, Field, Group } from './formParts'
import { inputClass, textareaClass } from './formStyles'
import { ITEM_TYPES, TIME_KINDS, type ItemFormValues } from './itemForm'

const t = copy.itinerary.editor

interface Props {
  form: UseFormReturn<ItemFormValues>
  members: Member[]
}

function TimeFields({ form }: Pick<Props, 'form'>) {
  const { register, control, formState } = form
  const kind = useWatch({ control, name: 'timeKind' })
  const listId = useId()
  const err = formState.errors
  return (
    <>
      <Group legend={t.time}>
        <div className="flex flex-wrap gap-2">
          {TIME_KINDS.map((k) => (
            <Choice
              key={k}
              type="radio"
              value={k}
              checked={kind === k}
              label={t.timeKinds[k]}
              {...register('timeKind')}
            />
          ))}
        </div>
      </Group>
      {(kind === 'exact' || kind === 'range') && (
        <div className="flex gap-3">
          <div className="flex-1">
            <Field label={kind === 'exact' ? t.at : t.start} error={err.start?.message}>
              {(f) => (
                <input
                  id={f.id}
                  type="time"
                  aria-invalid={f.invalid}
                  aria-describedby={f.describedBy}
                  className={inputClass}
                  {...register('start')}
                />
              )}
            </Field>
          </div>
          {kind === 'range' && (
            <div className="flex-1">
              <Field label={t.end} error={err.end?.message}>
                {(f) => (
                  <input
                    id={f.id}
                    type="time"
                    aria-invalid={f.invalid}
                    aria-describedby={f.describedBy}
                    className={inputClass}
                    {...register('end')}
                  />
                )}
              </Field>
            </div>
          )}
        </div>
      )}
      {kind === 'period' && (
        <Field label={t.period} hint={t.periodHint} error={err.label?.message}>
          {(f) => (
            <>
              <input
                id={f.id}
                list={listId}
                autoComplete="off"
                aria-invalid={f.invalid}
                aria-describedby={f.describedBy}
                className={inputClass}
                {...register('label')}
              />
              <datalist id={listId}>
                {t.periodPresets.map((p) => (
                  <option key={p} value={p} />
                ))}
              </datalist>
            </>
          )}
        </Field>
      )}
    </>
  )
}

function PlaceFields({ form }: Pick<Props, 'form'>) {
  const { register, formState } = form
  const err = formState.errors
  return (
    <Group legend={t.place}>
      <div className="flex flex-col gap-3">
        <Field label={t.placeName} error={err.placeName?.message}>
          {(f) => (
            <input
              id={f.id}
              autoComplete="off"
              aria-invalid={f.invalid}
              aria-describedby={f.describedBy}
              className={inputClass}
              {...register('placeName')}
            />
          )}
        </Field>
        <Field label={t.placeAddress}>
          {(f) => <input id={f.id} autoComplete="off" className={inputClass} {...register('placeAddress')} />}
        </Field>
        <Field label={t.placeLink} hint={t.placeLinkHint} error={err.placeUrl?.message}>
          {(f) => (
            <input
              id={f.id}
              type="url"
              inputMode="url"
              autoComplete="off"
              aria-invalid={f.invalid}
              aria-describedby={f.describedBy}
              className={inputClass}
              {...register('placeUrl')}
            />
          )}
        </Field>
      </div>
    </Group>
  )
}

function WhoFields({ form, members }: Props) {
  const chosen = useWatch({ control: form.control, name: 'participants' })
  const toggle = (id: string) => {
    const next = chosen.includes(id) ? chosen.filter((x) => x !== id) : [...chosen, id]
    form.setValue('participants', next, { shouldDirty: true, shouldValidate: form.formState.isSubmitted })
  }
  return (
    <Group legend={t.who} error={form.formState.errors.participants?.message}>
      <p className="m-0 text-label text-ink-3">{t.whoHint}</p>
      <div className="flex flex-wrap gap-2">
        {members.map((m) => (
          <Choice
            key={m.id}
            type="checkbox"
            checked={chosen.includes(m.id)}
            label={m.name}
            onChange={() => toggle(m.id)}
          />
        ))}
      </div>
    </Group>
  )
}

/** Every editable field of an item (product design §5.8). */
export function ItemFormFields({ form, members }: Props) {
  const { register, control, setValue, formState } = form
  const needsBooking = useWatch({ control, name: 'needsBooking' })
  const highlight = useWatch({ control, name: 'highlight' })
  const err = formState.errors
  return (
    <>
      <Field label={t.title} error={err.title?.message}>
        {(f) => (
          <input
            id={f.id}
            autoComplete="off"
            aria-invalid={f.invalid}
            aria-describedby={f.describedBy}
            className={inputClass}
            {...register('title')}
          />
        )}
      </Field>
      <TimeFields form={form} />
      <Field label={t.type}>
        {(f) => (
          <select id={f.id} className={inputClass} {...register('type')}>
            {ITEM_TYPES.map((ty) => (
              <option key={ty} value={ty}>
                {copy.itinerary.types[ty]}
              </option>
            ))}
          </select>
        )}
      </Field>
      <Field label={t.note} error={err.note?.message}>
        {(f) => (
          <textarea
            id={f.id}
            rows={3}
            aria-invalid={f.invalid}
            aria-describedby={f.describedBy}
            className={textareaClass}
            {...register('note')}
          />
        )}
      </Field>
      <PlaceFields form={form} />
      <WhoFields form={form} members={members} />
      <Switch
        label={t.needsBooking}
        description={t.needsBookingHint}
        checked={needsBooking}
        onChange={(v) => setValue('needsBooking', v, { shouldDirty: true })}
      />
      <Switch
        label={t.highlight}
        description={t.highlightHint}
        checked={highlight}
        onChange={(v) => setValue('highlight', v, { shouldDirty: true })}
      />
    </>
  )
}
