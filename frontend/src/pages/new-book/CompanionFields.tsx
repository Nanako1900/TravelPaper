import { useFieldArray, useWatch, type UseFormReturn } from 'react-hook-form'
import { Button, CloseIcon, SectionHeading } from '@/components/ui'
import { copy } from '@/copy'
import { Field, inputClass } from './Field'
import { MAX_COMPANIONS, type NewBookValues } from './formSchema'

const t = copy.newBook.form

/** Zero or more names of people coming along; each can be claimed later (product design §4.1). */
export function CompanionFields({ form }: { form: UseFormReturn<NewBookValues> }) {
  const { control, register, formState } = form
  const { fields, append, remove } = useFieldArray({ control, name: 'companions' })
  const names = useWatch({ control, name: 'companions' })
  const errors = formState.errors.companions

  return (
    <section aria-labelledby="new-book-companions" className="flex flex-col gap-3">
      <SectionHeading id="new-book-companions">{t.companionsHeading}</SectionHeading>
      <p className="m-0 text-secondary text-ink-3">{t.companionsHint}</p>
      {fields.length === 0 && <p className="m-0 text-secondary text-ink-2">{t.companionsEmpty}</p>}
      {fields.length > 0 && (
        <ul className="m-0 flex list-none flex-col gap-3 p-0">
          {fields.map((f, i) => (
            <li key={f.id} className="flex items-start gap-2">
              <Field label={t.companionLabel(i + 1)} error={errors?.[i]?.name?.message} className="flex-1">
                {(ids) => (
                  <input {...ids} autoComplete="off" className={inputClass} {...register(`companions.${i}.name`)} />
                )}
              </Field>
              <Button
                variant="secondary"
                className="mt-[26px] w-target px-0"
                aria-label={t.removeCompanion(i + 1, names[i]?.name.trim() ?? '')}
                onClick={() => remove(i)}
              >
                <CloseIcon width={18} height={18} aria-hidden="true" />
              </Button>
            </li>
          ))}
        </ul>
      )}
      <Button className="self-start" disabled={fields.length >= MAX_COMPANIONS} onClick={() => append({ name: '' })}>
        {t.addCompanion}
      </Button>
    </section>
  )
}
