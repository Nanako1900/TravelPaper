import type { Attachment } from '@/api/types'
import { copy } from '@/copy'
import { cn } from '@/lib/cn'
import { AuthImage } from './AuthImage'
import { isPdf } from './fileChecks'

interface Props {
  bookId: string
  attachment: Attachment
  onOpen: () => void
  /** Accessible name; defaults to "看 <filename>" / "打开 <filename>". */
  label?: string
  className?: string
}

/** One square thumbnail (a PDF shows as a labelled tile). Opens on click. */
export function AttachmentTile({ bookId, attachment, onOpen, label, className }: Props) {
  const t = copy.attachments
  const pdf = isPdf(attachment.mime)
  return (
    <button
      type="button"
      onClick={onOpen}
      aria-label={label ?? (pdf ? t.openPdf(attachment.filename) : t.open(attachment.filename))}
      className={cn(
        'relative block aspect-square w-full overflow-hidden rounded-control border border-line bg-muted p-0',
        className,
      )}
    >
      {pdf ? (
        <span className="flex h-full w-full flex-col items-center justify-center gap-1 bg-surface p-2">
          <span className="rounded-tag bg-removed-soft px-1.5 py-0.5 text-label font-bold text-removed">{t.pdf}</span>
          <span className="line-clamp-2 text-center text-label break-all text-ink-2">{attachment.filename}</span>
        </span>
      ) : (
        <AuthImage bookId={bookId} url={attachment.urls.thumb} alt="" className="h-full w-full object-cover" />
      )}
    </button>
  )
}
