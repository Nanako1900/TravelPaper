import { zodResolver } from '@hookform/resolvers/zod'
import { useId, useState } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import type { PhotoTarget, PhotoUploadParts } from '@/api/attachments.types'
import { BottomSheet, Button, Choice, Field, FieldGroup, FormFields, inputClass } from '@/components/ui'
import { copy } from '@/copy'
import { ACCEPT_IMAGES, checkFile } from '@/features/attachments'
import { blankPhotoValues, fieldsFor, ORIGINS, photoSchema, toPhotoParts, type PhotoFormValues } from './photoForm'

const t = copy.photos.sheet

export interface PhotoSheetProps {
  title: string
  target: PhotoTarget
  /** A stay or sight: an AI picture may not stand in for it. */
  isPlace: boolean
  busy: boolean
  error: string | null
  onSubmit: (file: File, parts: PhotoUploadParts) => void
  onClose: () => void
}

/**
 * Add a 配图: the picture and what kind it is. Our own picture needs nothing
 * more; one from elsewhere or made by an AI needs its source and the source's
 * HTTPS address, and is only shown inside the book (never shared or exported). Loaded on demand (the form library stays out of the first chunk).
 */
export default function PhotoSheet(props: PhotoSheetProps) {
  const { title, target, isPlace, busy, error, onSubmit, onClose } = props
  const formId = useId()
  const [file, setFile] = useState<File | null>(null)
  const [fileError, setFileError] = useState<string | null>(null)
  const { register, handleSubmit, formState, control } = useForm<PhotoFormValues>({
    resolver: zodResolver(photoSchema(isPlace)),
    defaultValues: blankPhotoValues(),
  })
  const origin = useWatch({ control, name: 'origin' })
  const errors = formState.errors
  const shows = fieldsFor(origin)

  const pickFile = (e: React.ChangeEvent<HTMLInputElement>) => {
    const next = e.target.files?.[0] ?? null
    setFile(next)
    setFileError(next ? checkFile(next, true) : t.fileRequired)
  }
  const submit = handleSubmit((values) => {
    if (!file) return setFileError(t.fileRequired)
    if (fileError) return
    onSubmit(file, toPhotoParts(values, target))
  })
  const footer = (
    <Button type="submit" form={formId} variant="primary" block busy={busy}>
      {t.save}
    </Button>
  )
  return (
    <BottomSheet open onClose={onClose} title={title} footer={footer}>
      <form
        id={formId}
        noValidate
        onSubmit={(e) => {
          if (!file) setFileError(t.fileRequired)
          void submit(e)
        }}
      >
        <FormFields saving={busy} className="flex flex-col gap-4">
          {error && (
            <p role="alert" className="m-0 text-secondary text-payable">
              {error}
            </p>
          )}
          <Field label={t.file} hint={t.fileHint} error={fileError ?? undefined}>
            {(f) => <input {...f} type="file" accept={ACCEPT_IMAGES} className={inputClass} onChange={pickFile} />}
          </Field>
          <FieldGroup legend={t.origin} error={errors.origin?.message}>
            <div className="flex flex-wrap gap-2">
              {ORIGINS.map((o) => (
                <Choice
                  key={o}
                  type="radio"
                  value={o}
                  checked={origin === o}
                  label={copy.photos.origin[o]}
                  {...register('origin')}
                />
              ))}
            </div>
          </FieldGroup>
          {shows.source && (
            <>
              <Field label={t.sourceName} hint={t.sourceNameHint[origin]} error={errors.sourceName?.message}>
                {(f) => <input {...f} autoComplete="off" className={inputClass} {...register('sourceName')} />}
              </Field>
              <Field label={t.sourceUrl} hint={t.sourceUrlHint} error={errors.sourceUrl?.message}>
                {(f) => (
                  <input {...f} type="url" autoComplete="off" className={inputClass} {...register('sourceUrl')} />
                )}
              </Field>
            </>
          )}
          {origin === 'external' && <p className="m-0 text-label text-ink-3">{t.externalNote}</p>}
          {origin === 'ai_generated' && <p className="m-0 text-label text-ink-3">{t.aiNote}</p>}
        </FormFields>
      </form>
    </BottomSheet>
  )
}
