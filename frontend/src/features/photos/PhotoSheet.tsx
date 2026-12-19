import { zodResolver } from '@hookform/resolvers/zod'
import { useId, useState } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { BottomSheet, Button, Choice, ConflictNotice, Field, FieldGroup, inputClass } from '@/components/ui'
import { copy } from '@/copy'
import { ACCEPT_IMAGES, checkFile } from '@/features/attachments'
import type { PhotoTargetType, PhotoUploadFields } from '@/api/attachments.types'
import { blankPhotoValues, ORIGINS, photoSchema, toPhotoFields, type PhotoFormValues } from './photoForm'

const t = copy.photos.sheet

export interface PhotoSheetConflict {
  by: string | null
  version: number
}

export interface PhotoSheetProps {
  title: string
  target: { type: PhotoTargetType; id: string }
  /** A stay or sight: an AI picture may not stand in for it. */
  isPlace: boolean
  /** For the default source of my own picture: "<name>拍的". */
  myName: string
  busy: boolean
  error: string | null
  conflict: PhotoSheetConflict | null
  onSubmit: (file: File, fields: PhotoUploadFields, version?: number) => void
  onUseTheirs: () => void
  onClose: () => void
}

/**
 * Add or replace a 配图: the picture, what kind it is, and its source. No
 * source, no save. Loaded on demand (the form library stays out of the first chunk).
 */
export default function PhotoSheet(props: PhotoSheetProps) {
  const { title, target, isPlace, myName, busy, error, conflict, onSubmit, onUseTheirs, onClose } = props
  const formId = useId()
  const [file, setFile] = useState<File | null>(null)
  const [fileError, setFileError] = useState<string | null>(null)
  const { register, handleSubmit, formState, control, getValues } = useForm<PhotoFormValues>({
    resolver: zodResolver(photoSchema(isPlace)),
    defaultValues: blankPhotoValues(myName),
  })
  const origin = useWatch({ control, name: 'origin' })
  const errors = formState.errors

  const pickFile = (e: React.ChangeEvent<HTMLInputElement>) => {
    const next = e.target.files?.[0] ?? null
    setFile(next)
    setFileError(next ? checkFile(next, true) : t.fileRequired)
  }
  const submit = handleSubmit((values) => {
    if (!file) return setFileError(t.fileRequired)
    if (fileError) return
    onSubmit(file, toPhotoFields(values, target))
  })
  const footer = (
    <Button type="submit" form={formId} variant="primary" block disabled={busy}>
      {t.save}
    </Button>
  )
  return (
    <BottomSheet open onClose={onClose} title={title} footer={footer}>
      <form
        id={formId}
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          if (!file) setFileError(t.fileRequired)
          void submit(e)
        }}
      >
        {conflict && (
          <ConflictNotice
            by={conflict.by}
            theirs={t.theirs}
            onUseTheirs={onUseTheirs}
            onUseMine={() => file && onSubmit(file, toPhotoFields(getValues(), target), conflict.version)}
            busy={busy}
          />
        )}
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
        <Field label={t.sourceName} hint={t.sourceNameHint} error={errors.sourceName?.message}>
          {(f) => <input {...f} autoComplete="off" className={inputClass} {...register('sourceName')} />}
        </Field>
        <Field
          label={t.sourceUrl}
          hint={origin === 'external' ? t.sourceUrlHint : t.optional}
          error={errors.sourceUrl?.message}
        >
          {(f) => <input {...f} type="url" autoComplete="off" className={inputClass} {...register('sourceUrl')} />}
        </Field>
        <div className="flex gap-2">
          <Field className="flex-1" label={t.author} hint={t.optional} error={errors.author?.message}>
            {(f) => <input {...f} autoComplete="off" className={inputClass} {...register('author')} />}
          </Field>
          <Field className="flex-1" label={t.license} hint={t.optional} error={errors.license?.message}>
            {(f) => <input {...f} autoComplete="off" className={inputClass} {...register('license')} />}
          </Field>
        </div>
        {origin === 'external' && <p className="m-0 text-label text-ink-3">{t.externalNote}</p>}
      </form>
    </BottomSheet>
  )
}
