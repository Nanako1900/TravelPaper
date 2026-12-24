import { zodResolver } from '@hookform/resolvers/zod'
import { useId, useState } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import type { Page } from '@/api/types'
import { BottomSheet, Button, Field, FormFields, inputClass, textareaClass } from '@/components/ui'
import { copy } from '@/copy'
import { Markdown } from '@/features/book/Markdown'
import { cn } from '@/lib/cn'
import { formatDayLabel } from '@/lib/time'
import { pageDefaults, pageSchema, type PageValues } from './pageForm'

const e = copy.book.pages.editor

interface PageEditorSheetProps {
  /** null: a new page */
  page: Page | null
  dates: string[]
  busy: boolean
  onSave: (values: PageValues) => void
  onClose: () => void
}

/** Title, Markdown body (shown back as it will read), and the day it hangs on. */
export function PageEditorSheet({ page, dates, busy, onSave, onClose }: PageEditorSheetProps) {
  const formId = useId()
  const [preview, setPreview] = useState(false)
  const { register, handleSubmit, formState, control } = useForm<PageValues>({
    resolver: zodResolver(pageSchema),
    defaultValues: pageDefaults(page),
  })
  const body = useWatch({ control, name: 'body_md' })
  return (
    <BottomSheet
      open
      onClose={onClose}
      title={page ? e.editTitle : e.newTitle}
      footer={
        <Button type="submit" form={formId} variant="primary" block busy={busy}>
          {page ? e.save : e.add}
        </Button>
      }
    >
      <form id={formId} noValidate onSubmit={handleSubmit(onSave)}>
        <FormFields saving={busy} className="flex flex-col gap-3">
          <Field label={e.title} error={formState.errors.title?.message}>
            {(x) => <input {...x} autoComplete="off" className={inputClass} {...register('title')} />}
          </Field>
          <Field label={e.body} hint={e.bodyHint} error={formState.errors.body_md?.message}>
            {(x) => (
              <textarea
                {...x}
                rows={10}
                className={cn(textareaClass, 'font-mono text-[14px]')}
                {...register('body_md')}
              />
            )}
          </Field>
          <Field label={e.pinned}>
            {(x) => (
              <select {...x} className={inputClass} {...register('pinned_date')}>
                <option value="">{copy.book.pages.notPinned}</option>
                {dates.map((d, i) => (
                  <option key={d} value={d}>
                    {`${copy.book.reader.dayNumber(i + 1)} · ${formatDayLabel(d)}`}
                  </option>
                ))}
              </select>
            )}
          </Field>
          <Button aria-expanded={preview} className="self-start" onClick={() => setPreview((p) => !p)}>
            {e.preview}
          </Button>
          {preview && (
            <div className="rounded-control border border-line bg-ground p-3">
              {body.trim() ? (
                <Markdown source={body} className="text-[15px] leading-7" />
              ) : (
                <p className="m-0 text-ink-3">{e.previewEmpty}</p>
              )}
            </div>
          )}
        </FormFields>
      </form>
    </BottomSheet>
  )
}
