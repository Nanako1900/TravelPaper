import { useMemo, useState } from 'react'
import { useAttachmentsById } from '@/api/attachments'
import type { Attachment } from '@/api/types'
import { errorCode } from '@/lib/errors'

/**
 * The files on an expense, a booking or an item. There is no list endpoint:
 * the entity names them in `attachment_ids` and each is read by id (in
 * parallel, cached per id). Files uploaded here show at once, before the
 * entity is read again; an id that answers 404 (deleted, or its upload
 * taken back) is simply not shown.
 */
export function useAttachmentList(bookId: string, attachmentIds: readonly string[] | undefined) {
  const [added, setAdded] = useState<string[]>([])
  const ids = useMemo(() => [...new Set([...(attachmentIds ?? []), ...added])], [attachmentIds, added])
  const { entries } = useAttachmentsById(bookId, ids)
  const items: Attachment[] = []
  const failed: (typeof entries)[number]['query'][] = []
  let pending = false
  for (const { query } of entries) {
    if (query.isSuccess) items.push(query.data)
    else if (query.isPending) pending = true
    else if (query.isError && errorCode(query.error) !== 'not_found') failed.push(query)
  }
  return {
    items,
    /** Still reading and nothing to show yet. */
    isPending: pending && items.length === 0,
    error: failed[0]?.error ?? null,
    retry: () => failed.forEach((q) => void q.refetch()),
    /** Show a just-uploaded file before its entity is read again. */
    add: (id: string) => setAdded((x) => (x.includes(id) ? x : [...x, id])),
  }
}
