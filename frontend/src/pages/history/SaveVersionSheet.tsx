import { zodResolver } from '@hookform/resolvers/zod'
import { useId } from 'react'
import { Controller, useForm } from 'react-hook-form'
import { z } from 'zod'
import { BottomSheet, Button, Field, FormFields, inputClass, Switch } from '@/components/ui'
import { history as historyCopy } from '@/copy/history'

const t = historyCopy.saveSheet

const schema = z.object({
  name: z.string().trim().min(1, t.nameRequired).max(40, t.nameTooLong),
  final: z.boolean(),
})

type Values = z.infer<typeof schema>

interface Props {
  busy: boolean
  onSave: (name: string, final: boolean) => void
  onClose: () => void
}

/** 存一版: a name, and optionally make it the 定稿 at once. */
export function SaveVersionSheet({ busy, onSave, onClose }: Props) {
  const formId = useId()
  const { register, handleSubmit, formState, control } = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: { name: '', final: false },
  })
  return (
    <BottomSheet
      open
      onClose={onClose}
      title={t.title}
      footer={
        <Button type="submit" form={formId} variant="primary" block busy={busy}>
          {t.submit}
        </Button>
      }
    >
      <form id={formId} noValidate onSubmit={handleSubmit((v) => onSave(v.name.trim(), v.final))}>
        <FormFields saving={busy} className="flex flex-col gap-4">
          <Field label={t.name} hint={t.nameHint} error={formState.errors.name?.message}>
            {(f) => <input {...f} className={inputClass} placeholder={t.namePlaceholder} {...register('name')} />}
          </Field>
          <Controller
            control={control}
            name="final"
            render={({ field }) => (
              <Switch checked={field.value} onChange={field.onChange} label={t.final} description={t.finalHint} />
            )}
          />
        </FormFields>
      </form>
    </BottomSheet>
  )
}
