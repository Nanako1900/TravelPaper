import { zodResolver } from '@hookform/resolvers/zod'
import { useForm } from 'react-hook-form'
import { z } from 'zod'
import { MARKDOWN_MAX } from '@/api/book.types'
import type { Journal } from '@/api/types'
import { Button, Field, FormFields, textareaClass } from '@/components/ui'
import { copy } from '@/copy'
import { cn } from '@/lib/cn'

const j = copy.book.journal

const schema = z.object({ body: z.string().refine((s) => [...s].length <= MARKDOWN_MAX, j.tooLong) })
type Values = z.infer<typeof schema>

interface JournalEditorProps {
  mine: Journal | null
  /** "已保存 · 12/18 22:30", or null while I have not written that day. */
  savedLabel: string | null
  saving: boolean
  onSave: (text: string) => void
}

/**
 * My entry for the day. An explicit 保存 with a status line that always says
 * whether what is in the box is saved. Remounted (by key) when my entry
 * changes on the server, so the box starts from the saved text.
 */
export function JournalEditor({ mine, savedLabel, saving, onSave }: JournalEditorProps) {
  const { register, handleSubmit, formState } = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: { body: mine?.body_md ?? '' },
  })
  const status = saving ? j.saving : formState.isDirty ? j.unsaved : (savedLabel ?? j.nothingYet)
  return (
    <form noValidate className="flex flex-col gap-2" onSubmit={handleSubmit((v) => onSave(v.body))}>
      <FormFields saving={saving}>
        <Field label={j.mineLabel} hint={j.mineHint} error={formState.errors.body?.message}>
          {(x) => (
            <textarea {...x} rows={6} className={cn(textareaClass, 'text-[15px] leading-7')} {...register('body')} />
          )}
        </Field>
      </FormFields>
      <div className="flex items-center justify-between gap-3">
        <p role="status" className={cn('m-0 text-secondary', formState.isDirty ? 'text-attention' : 'text-ink-3')}>
          {status}
        </p>
        <Button type="submit" variant="primary" disabled={!formState.isDirty} busy={saving}>
          {j.save}
        </Button>
      </div>
    </form>
  )
}
