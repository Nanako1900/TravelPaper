import { Button } from '@/components/ui'
import { copy } from '@/copy'
import type { Uploads } from './useUploads'

const t = copy.attachments.upload

/** Files on their way up: progress, and for a refused or failed one the reason, 重试 and 不传了. */
export function UploadList({ uploads }: { uploads: Uploads }) {
  if (uploads.entries.length === 0) return null
  return (
    <ul aria-label={t.heading} className="m-0 flex list-none flex-col gap-2 p-0">
      {uploads.entries.map((e) => (
        <li key={e.key} className="flex flex-col gap-1.5 rounded-control border border-line bg-surface px-3 py-2">
          <div className="flex items-center justify-between gap-2">
            <span className="min-w-0 truncate text-secondary font-medium">{e.file.name}</span>
            {e.status === 'waiting' && <span className="flex-none text-label text-ink-3">{t.waiting}</span>}
          </div>
          {e.status === 'uploading' && (
            <progress
              className="h-1.5 w-full accent-accent"
              aria-label={t.progress(e.file.name)}
              max={100}
              value={Math.round(e.progress * 100)}
            />
          )}
          {(e.status === 'failed' || e.status === 'rejected') && (
            <>
              <p role="alert" className="m-0 text-secondary text-payable">
                {e.status === 'failed' ? `${t.failed} · ${e.error ?? ''}` : e.error}
              </p>
              <div className="flex gap-2">
                {e.status === 'failed' && <Button onClick={() => uploads.retry(e.key)}>{t.retry}</Button>}
                <Button variant="link" aria-label={t.dismissNamed(e.file.name)} onClick={() => uploads.dismiss(e.key)}>
                  {t.dismiss}
                </Button>
              </div>
            </>
          )}
        </li>
      ))}
    </ul>
  )
}
