import { ErrorState, Skeleton } from '@/components/ui'
import { copy } from '@/copy'
import { itemDetail } from '@/copy/itemDetail'
import { AttachmentTile, FilePickers, UploadList } from '@/features/attachments'
import { VOUCHERS_ID, type ItemVouchers } from './useItemVouchers'

const t = itemDetail.vouchers

/**
 * 凭证: the order screenshots, tickets and PDFs of the item and its booking,
 * large enough to find at a counter, each opening full screen (PDFs in a new
 * tab); a kept one says 「已存到手机」 and opens offline. Adding goes through
 * the usual upload (camera or files). Removing stays in the editor. Nothing is
 * drawn when there is nothing to show and nothing may be added.
 */
export function DetailVouchers({
  bookId,
  vouchers,
  readOnly,
  level,
}: {
  bookId: string
  vouchers: ItemVouchers
  readOnly: boolean
  /** The heading level of the detail's sections. */
  level: 2 | 3
}) {
  const H = level === 2 ? 'h2' : 'h3'
  const { list, uploads, viewer } = vouchers
  if (readOnly && !list.isPending && !list.error && list.items.length === 0) return null
  return (
    <section id={VOUCHERS_ID} aria-labelledby={`${VOUCHERS_ID}-h`} className="flex scroll-mt-4 flex-col gap-2">
      <H id={`${VOUCHERS_ID}-h`} className="m-0 text-[15px] font-semibold">
        {t.heading}
      </H>
      {list.isPending && <Skeleton className="h-24 w-24" />}
      {list.error && <ErrorState title={copy.attachments.loadFailed} error={list.error} onRetry={list.retry} />}
      {list.items.length > 0 && (
        <ul className="m-0 grid list-none grid-cols-3 gap-2 p-0 min-[420px]:grid-cols-4">
          {list.items.map((a) => (
            <li key={a.id}>
              <AttachmentTile bookId={bookId} attachment={a} onOpen={() => viewer.open(a)} />
            </li>
          ))}
        </ul>
      )}
      {!readOnly && (
        <>
          {!list.isPending && list.items.length === 0 && <p className="m-0 text-secondary text-ink-3">{t.hint}</p>}
          <FilePickers onFiles={uploads.add} />
          <UploadList uploads={uploads} />
        </>
      )}
      {viewer.element}
    </section>
  )
}
