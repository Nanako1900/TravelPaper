import { useId } from 'react'
import { buttonClass, CloseIcon } from '@/components/ui'
import { copy } from '@/copy'
import { checkFile } from '@/features/attachments'
import { cn } from '@/lib/cn'

const q = copy.ledger.sheet.quick

interface Props {
  file: File | null
  onFile: (file: File | null) => void
  /** Why a picked file was refused (type, size), or null. */
  onProblem: (problem: string | null) => void
  disabled?: boolean
}

const previews = new WeakMap<File, string>()

/**
 * A preview of the picked picture: one object URL per file, kept while the
 * page lives (a few receipts at most; revoking on unmount would break the
 * picture on a StrictMode remount).
 */
function previewOf(file: File): string | null {
  if (typeof URL.createObjectURL !== 'function') return null
  let url = previews.get(file)
  if (!url) {
    try {
      url = URL.createObjectURL(file)
    } catch {
      return null
    }
    previews.set(file, url)
  }
  return url
}

/**
 * 拍小票 on a new expense, compact enough to sit beside 说明: opens the
 * camera; the picture waits here (its thumbnail retakes it) and is uploaded
 * onto the expense right after 记下, in the same change set (one 撤回 takes
 * back both). Checked for type and size before it is kept; a refusal goes
 * to `onProblem`.
 */
export function ReceiptPicker({ file, onFile, onProblem, disabled = false }: Props) {
  const id = useId()
  const preview = file ? previewOf(file) : null
  const pick = (e: React.ChangeEvent<HTMLInputElement>) => {
    const next = e.target.files?.[0] ?? null
    e.target.value = ''
    if (!next) return
    const why = checkFile(next)
    onProblem(why)
    if (!why) onFile(next)
  }
  const input = (
    <input
      id={id}
      type="file"
      accept="image/*"
      capture="environment"
      className="sr-only"
      disabled={disabled}
      onChange={pick}
    />
  )
  if (!file) {
    return (
      <label
        htmlFor={id}
        className={cn(
          buttonClass({ variant: 'secondary' }),
          'flex-none cursor-pointer focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-accent',
          disabled && 'pointer-events-none opacity-50',
        )}
      >
        {q.receipt}
        {input}
      </label>
    )
  }
  return (
    <div className="flex flex-none items-center">
      <label
        htmlFor={id}
        className="relative flex h-target w-target cursor-pointer items-center justify-center overflow-hidden rounded-control border border-line-strong bg-muted text-label text-ink-2 focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-accent"
      >
        {preview ? (
          <img src={preview} alt="" className="h-full w-full object-cover" />
        ) : (
          <span aria-hidden="true">{q.receiptShort}</span>
        )}
        <span className="sr-only">{q.receiptRetake}</span>
        {input}
      </label>
      <span className="sr-only">{q.receiptPicked(file.name)}</span>
      <button
        type="button"
        onClick={() => onFile(null)}
        aria-label={q.receiptRemove}
        className="flex h-target w-9 flex-none items-center justify-center rounded-control text-ink-3"
      >
        <CloseIcon aria-hidden="true" />
      </button>
    </div>
  )
}
