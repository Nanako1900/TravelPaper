import { zodResolver } from '@hookform/resolvers/zod'
import { useId, useState } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import type { PhotoTarget, PhotoUploadParts } from '@/api/attachments.types'
import { BottomSheet, Button, Choice, Field, FieldGroup, inputClass } from '@/components/ui'
import { copy } from '@/copy'
import { ACCEPT_IMAGES, checkFile } from '@/features/attachments'
import {
  blankPhotoValues,
  fieldsFor,
  ORIGINS,
  photoSchema,
  toPhotoParts,
  valuesForOrigin,
  type PhotoFormValues,
} from './photoForm'

const t = copy.photos.sheet

export interface PhotoSheetProps {
  title: string
  target: PhotoTarget
  /** A stay or sight: an AI picture may not stand in for it. */
  isPlace: boolean
  /** For the defaults of my own picture: "<name>拍的", author <name>. */
  myName: string
  busy: boolean
  error: string | null
  onSubmit: (file: File, parts: PhotoUploadParts) => void
  onClose: () => void
}

/**
 * Add a 配图: the picture, what kind it is, and its credit. The fields follow
 * the kind: a picture from the web or an AI also needs its HTTPS address.
 * No credit, no save. Loaded on demand (the form library stays out of the first chunk).
 */
export default function PhotoSheet(props: PhotoSheetProps) {
  const { title, target, isPlace, myName, busy, error, onSubmit, onClose } = props
  const formId = useId()
  const [file, setFile] = useState<File | null>(null)
  const [fileError, setFileError] = useState<string | null>(null)
  const { register, handleSubmit, formState, control, getValues, reset } = useForm<PhotoFormValues>({
    resolver: zodResolver(photoSchema(isPlace)),
    defaultValues: blankPhotoValues(myName),
  })
  const origin = useWatch({ control, name: 'origin' })
  const errors = formState.errors
  const shows = fieldsFor(origin)
  const originField = register('origin')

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
    <Button type="submit" form={formId} variant="primary" block disabled={busy}>
      {t.save}
    </Button>
  )
  const text = (name: 'sourceName' | 'author' | 'license', label: string, hint?: string) => (
    <Field label={label} hint={hint} error={errors[name]?.message}>
      {(f) => <input {...f} autoComplete="off" className={inputClass} {...register(name)} />}
    </Field>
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
                {...originField}
                onChange={(e) => {
                  reset(valuesForOrigin(getValues(), o, myName), { keepErrors: false })
                  void originField.onChange(e)
                }}
              />
            ))}
          </div>
        </FieldGroup>
        {text('sourceName', t.sourceName, t.sourceNameHint[origin])}
        {shows.sourceUrl && (
          <Field label={t.sourceUrl} hint={t.sourceUrlHint} error={errors.sourceUrl?.message}>
            {(f) => <input {...f} type="url" autoComplete="off" className={inputClass} {...register('sourceUrl')} />}
          </Field>
        )}
        <div className="flex gap-2">
          <div className="flex-1">{text('author', t.author)}</div>
          <div className="flex-1">{text('license', t.license)}</div>
        </div>
        {origin === 'external' && <p className="m-0 text-label text-ink-3">{t.externalNote}</p>}
        {origin === 'ai_generated' && <p className="m-0 text-label text-ink-3">{t.aiNote}</p>}
      </form>
    </BottomSheet>
  )
}
