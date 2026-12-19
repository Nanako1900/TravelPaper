import { useState } from 'react'
import { openAttachmentInNewTab } from '@/api/attachments'
import type { Attachment } from '@/api/types'
import { useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { AttachmentViewer } from './AttachmentViewer'
import { isPdf } from './fileChecks'

/** `open(att)`: an image in the full-screen viewer, a PDF in a new tab. Render `element`. */
export function useOpenAttachment(bookId: string) {
  const toast = useUndoToast()
  const [viewing, setViewing] = useState<Attachment | null>(null)
  const open = (att: Attachment) => {
    if (!isPdf(att.mime)) return setViewing(att)
    openAttachmentInNewTab(att).catch(() => toast.show({ message: copy.attachments.viewer.openFailed }))
  }
  const element = viewing ? (
    <AttachmentViewer bookId={bookId} attachment={viewing} onClose={() => setViewing(null)} />
  ) : null
  return { open, element }
}
