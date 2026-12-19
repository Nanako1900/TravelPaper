import type { ExportFormat } from '@/api/book.types'
import { useExport, type ExportFile } from '@/api/share'
import { BottomSheet, Button, useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { errorText } from '@/lib/errors'

const t = copy.book.export

/** Hand the file to the browser as a download. */
function saveFile({ blob, filename }: ExportFile): void {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  a.rel = 'noopener'
  document.body.append(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

const OPTIONS: { format: ExportFormat; label: string; hint: string }[] = [
  { format: 'markdown', label: t.markdown, hint: t.markdownHint },
  { format: 'archive', label: t.archive, hint: t.archiveHint },
]

/** 导出 (product design §7.6): Markdown to read, or the whole book as data plus attachments. */
export function ExportSheet({ bookId, onClose }: { bookId: string; onClose: () => void }) {
  const toast = useUndoToast()
  const run = useExport(bookId)
  const start = (format: ExportFormat) =>
    run.mutate(format, {
      onSuccess: (file) => {
        saveFile(file)
        toast.show({ message: t.done(file.filename) })
        onClose()
      },
    })
  return (
    <BottomSheet open onClose={onClose} title={t.title}>
      <div className="flex flex-col gap-4">
        <p className="m-0 text-secondary text-ink-2">{t.intro}</p>
        {OPTIONS.map((o) => (
          <div key={o.format} className="flex flex-col gap-1">
            <Button block disabled={run.isPending} onClick={() => start(o.format)}>
              {run.isPending && run.variables === o.format ? t.working : o.label}
            </Button>
            <p className="m-0 text-label text-ink-3">{o.hint}</p>
          </div>
        ))}
        {run.error && (
          <p role="alert" className="m-0 text-secondary text-attention">
            {errorText(run.error)}
          </p>
        )}
      </div>
    </BottomSheet>
  )
}
