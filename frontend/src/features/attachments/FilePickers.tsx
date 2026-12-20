import { useId } from 'react'
import { buttonClass, type ButtonVariant } from '@/components/ui'
import { copy } from '@/copy'
import { cn } from '@/lib/cn'
import { ACCEPT_FILES } from './fileChecks'

interface Props {
  onFiles: (files: FileList | null) => void
  disabled?: boolean
  /** The camera button's look; 选文件 is always secondary. */
  cameraVariant?: ButtonVariant
  className?: string
}

/**
 * 拍一张 (the phone's camera, via `capture`) and 选文件 (several images or PDFs).
 * Real file inputs, visually hidden inside a button-shaped label, so they work
 * with the keyboard and screen readers. Each input is reset after a pick so
 * the same file can be chosen again.
 */
export function FilePickers({ onFiles, disabled = false, cameraVariant = 'secondary', className }: Props) {
  const camId = useId()
  const fileId = useId()
  const t = copy.attachments
  const pick = (e: React.ChangeEvent<HTMLInputElement>) => {
    onFiles(e.target.files)
    e.target.value = ''
  }
  const label = (variant: ButtonVariant) =>
    cn(
      buttonClass({ variant }),
      'cursor-pointer focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-accent',
      disabled && 'pointer-events-none opacity-50',
    )
  return (
    <div className={cn('flex flex-wrap gap-2', className)}>
      <label htmlFor={camId} className={label(cameraVariant)}>
        {t.takePhoto}
        <input
          id={camId}
          type="file"
          accept="image/*"
          capture="environment"
          className="sr-only"
          disabled={disabled}
          onChange={pick}
        />
      </label>
      <label htmlFor={fileId} className={label('secondary')}>
        {t.chooseFile}
        <input
          id={fileId}
          type="file"
          accept={ACCEPT_FILES}
          multiple
          className="sr-only"
          disabled={disabled}
          onChange={pick}
        />
      </label>
    </div>
  )
}
